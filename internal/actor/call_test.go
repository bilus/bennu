package actor_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"testing"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/pkg/bus"
)

// desk stands in for an actor system: it records each request and answers with reply.
type desk struct {
	reply any
	err   error //exhaustruct:optional
	asked []string
	names map[string]actorsys.PID //exhaustruct:optional by the spec's and the actor's name
	lost  error                   //exhaustruct:optional the error of a lookup
}

func (d *desk) Call(_ context.Context, to actorsys.PID, m actorsys.Message) (any, error) {
	d.asked = append(d.asked, fmt.Sprint("call ", to, " ", m.Name))
	return d.reply, d.err
}

func (d *desk) Cast(_ context.Context, to actorsys.PID, m actorsys.Message) error {
	d.asked = append(d.asked, fmt.Sprint("cast ", to, " ", m.Name))
	return d.err
}

func (d *desk) Broadcast(topic actorsys.TopicAddress, m actorsys.Message) error {
	d.asked = append(d.asked, "broadcast "+topic.Type+"/"+topic.Name+" "+m.Name)
	return d.err
}

func (d *desk) Subscribe(topic bus.Topic, sub actorsys.PID) error {
	d.asked = append(d.asked, fmt.Sprint("subscribe ", topic.Address().Type, "/", topic.Address().Name, " as ", sub))
	return d.err
}

func (d *desk) Kill(to actorsys.PID) error {
	d.asked = append(d.asked, fmt.Sprint("kill ", to))
	return d.err
}

func (d *desk) Whereis(_ context.Context, spec, name string) (actorsys.PID, bool, error) {
	holder, held := d.names[spec+"/"+name]
	return holder, held, d.lost
}

// process returns the address of the process at(id).
func process(id uint64) actorsys.ActorAddress { return actor.NewAddress[reader](at(id), "") }

// at returns the PID with that ID on the node n.
func at(id uint64) actorsys.PID { return actorsys.PID{Node: "n", ID: id} }

func ctxAt(d *desk) livectx.Ctx {
	return livectx.WithActors(livectx.New(context.Background(), "", new(url.URL), nil, false), d)
}

func TestCall_returnsTypedReply(t *testing.T) {
	d := &desk{reply: 3, asked: nil}
	got, err := actor.Call[int](ctxAt(d), process(4), "Count", []any{1, ""})
	if got != 3 || err != nil {
		t.Fatalf("Call = %d, %v; want 3", got, err)
	}
	if len(d.asked) != 1 || d.asked[0] != "call <n.4> Count" {
		t.Fatalf("the actor system got %v", d.asked)
	}
}

func TestCall_zeroValueWithoutReply(t *testing.T) {
	d := &desk{reply: nil, asked: nil}
	if got, err := actor.Call[any](ctxAt(d), process(4), "Store", []any{"b"}); got != nil || err != nil {
		t.Fatalf("Call = %v, %v; want nil, nil", got, err)
	}
	d.err = errFull
	if _, err := actor.Call[int](ctxAt(d), process(4), "Store", []any{"b"}); !errors.Is(err, errFull) {
		t.Fatalf("Call = %v; want the handler's error", err)
	}
}

func TestCall_errorOnReplyTypeMismatch(t *testing.T) {
	d := &desk{reply: 3, asked: nil}
	_, err := actor.Call[string](ctxAt(d), process(4), "Count", nil)
	const want = "actor: handler Count replied with a int, not a string"
	if err == nil || err.Error() != want {
		t.Fatalf("Call = %v; want %s", err, want)
	}
}

func TestSend_queuesOnProcess(t *testing.T) {
	d := &desk{reply: nil, asked: nil}
	if err := actor.Cast(ctxAt(d), process(5), "Clear", nil); err != nil {
		t.Fatal(err)
	}
	if len(d.asked) != 1 || d.asked[0] != "cast <n.5> Clear" {
		t.Fatalf("the actor system got %v", d.asked)
	}
}

func TestCall_errorWithoutActorSystem(t *testing.T) {
	bare := livectx.New(context.Background(), "", new(url.URL), nil, false)
	const want = "livectx: the context has no actor system"
	if _, err := actor.Call[int](bare, process(4), "Count", nil); err == nil || err.Error() != want {
		t.Fatalf("Call = %v; want %s", err, want)
	}
	if err := actor.Cast(bare, process(5), "Clear", nil); err == nil || err.Error() != want {
		t.Fatalf("Cast = %v; want %s", err, want)
	}
}

func TestCall_nameDecidesOverPID(t *testing.T) {
	d := &desk{reply: 3, asked: nil, names: map[string]actorsys.PID{actor.SpecName[reader]() + "/r1": at(7)}}
	to := actor.NewAddress[reader](at(4), "r1")
	if got, err := actor.Call[int](ctxAt(d), to, "Count", nil); got != 3 || err != nil {
		t.Fatalf("Call = %d, %v; want 3", got, err)
	}
	d.names[actor.SpecName[reader]()+"/r1"] = at(8)
	if err := actor.Cast(ctxAt(d), to, "Clear", nil); err != nil {
		t.Fatal(err)
	}
	if want := []string{"call <n.7> Count", "cast <n.8> Clear"}; !slices.Equal(d.asked, want) {
		t.Fatalf("the actor system got %v; want %v, the holder at the time of each message", d.asked, want)
	}
}

func TestCall_errorWithoutHolderOfName(t *testing.T) {
	errDown := errors.New("the registry is down")
	for name, c := range map[string]struct{ lost, want error }{
		"a free name":     {nil, actorsys.ErrNoProcess},
		"a failed lookup": {errDown, errDown},
	} {
		t.Run(name, func(t *testing.T) {
			d := &desk{reply: 3, asked: nil, lost: c.lost}
			to := actor.NewAddress[reader](at(4), "r1")
			if _, err := actor.Call[int](ctxAt(d), to, "Count", nil); !errors.Is(err, c.want) {
				t.Fatalf("Call = %v; want %v", err, c.want)
			}
			if err := actor.Cast(ctxAt(d), to, "Clear", nil); !errors.Is(err, c.want) {
				t.Fatalf("Cast = %v; want %v", err, c.want)
			}
			if len(d.asked) != 0 {
				t.Fatalf("the actor system got %v; want no message to the old PID", d.asked)
			}
		})
	}
}
