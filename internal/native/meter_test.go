package native_test

import (
	"reflect"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

// ledger counts what the meters of a stress run did, across all systems.
type ledger struct {
	added  atomic.Int64 // the Add handlers that ran
	noted  atomic.Int64 // the Note handlers that ran
	ticked atomic.Int64 // the Tick handlers that ran
}

// meter is the actor of the stress test.
type meter struct {
	actor.Actor

	ledger *ledger
	sum    int
}

var ticks = actorsys.TopicAddress{Type: "native_test.Ticks", Name: "stress"}

func (m *meter) OnInit(lv livectx.Ctx) error {
	return livectx.Subscribe(lv, bus.NewTopic(ticks, map[string][]reflect.Type{"Tick": nil}), m.PID()) //nolint:wrapcheck // the test reads the error as it is
}

func (m *meter) Add(_ livectx.Ctx, n int) (int, error) {
	m.sum += n
	m.ledger.added.Add(1)
	return m.sum, nil
}

// Echo returns its argument, so a caller can tell its own reply from another caller's.
func (*meter) Echo(_ livectx.Ctx, token int64) (int64, error) { return token, nil }

func (m *meter) Note(livectx.Ctx) { m.ledger.noted.Add(1) }

func (m *meter) Tick(livectx.Ctx) { m.ledger.ticked.Add(1) }

// Quit ends the meter's goroutine.
func (*meter) Quit(livectx.Ctx) error {
	runtime.Goexit()
	return nil
}

func TestActorSystem_Call_returnsResultOfHandlerThatRanBeforeActorEnded(t *testing.T) {
	sys := native.NewActorSystem()
	counts := new(ledger)
	spec, err := actor.NewSpec[livectx.Ctx](func() (*meter, error) {
		return &meter{Actor: actor.Actor{}, ledger: counts, sum: 0}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	acked := 0
	for range 3000 {
		pid, err := sys.Spawn(spec)
		if err != nil {
			t.Fatal(err)
		}
		quit := make(chan struct{})
		go func() {
			defer close(quit)
			_, _ = sys.Call(t.Context(), pid, actorsys.Message{Name: "Quit", Args: nil})
		}()
		if _, err := sys.Call(t.Context(), pid, actorsys.Message{Name: "Add", Args: []any{1}}); err == nil {
			acked++
		}
		<-quit
	}
	if ran := int(counts.added.Load()); acked != ran {
		t.Fatalf("%d Add calls returned a total, and %d Add handlers ran; want the same number", acked, ran)
	}
}
