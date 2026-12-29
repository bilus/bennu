package bus_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/bilus/bennu/pkg/bus"
)

var (
	errOverdrawn = errors.New("overdrawn")
	// till is the one process of the node "shop" in these tests.
	till = bus.PID{Node: "shop", ID: 1}
)

// shop is the receiver of the node "shop": its process till has the methods
// Pack(int64, *parcel), Audit(), Hold() and Note(string).
type shop struct {
	mu    sync.Mutex
	notes []string
	// held is closed by a test to let Hold return.
	held chan struct{}
	// left receives the error of Hold's context when the context ends before held closes.
	left chan error
}

func (*shop) Params(to bus.PID, method string) ([]reflect.Type, error) {
	if to != till {
		return nil, fmt.Errorf("shop: %s on %v: %w", method, to, bus.ErrNoProcess)
	}
	switch method {
	case "Pack":
		return []reflect.Type{reflect.TypeFor[int64](), reflect.TypeFor[*parcel]()}, nil
	case "Audit", "Hold":
		return nil, nil
	case "Note":
		return []reflect.Type{reflect.TypeFor[string]()}, nil
	}
	return nil, fmt.Errorf("shop: %w: the till has no method %s", bus.ErrBadCall, method)
}

func (s *shop) Send(_ bus.PID, m bus.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notes = append(s.notes, fmt.Sprint(m.Name, m.Args))
	return nil
}

func (s *shop) Call(ctx context.Context, _ bus.PID, m bus.Message) (any, error) {
	switch m.Name {
	case "Pack":
		p, _ := m.Args[1].(*parcel)
		count, _ := m.Args[0].(int64)
		return &parcel{ID: p.ID * int(count), To: p.To}, nil
	case "Hold":
		select {
		case <-s.held:
			return "released", nil
		case <-ctx.Done():
			s.left <- ctx.Err()
			return nil, ctx.Err() //nolint:wrapcheck // the test reads the error as it is
		}
	}
	return 3, errOverdrawn
}

func (s *shop) noted() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.notes...)
}

// served returns a bus for callers and the shop that a second bus on the same transport serves.
func served(t *testing.T) (caller bus.Bus, s *shop, stop func()) {
	t.Helper()
	here, there := twoBuses()
	s = &shop{mu: sync.Mutex{}, notes: nil, held: make(chan struct{}), left: make(chan error, 1)}
	stop, err := there.Serve("shop", s)
	if err != nil {
		t.Fatal(err)
	}
	return here, s, stop
}

func TestNetwork_Call_returnsResultInItsType(t *testing.T) {
	caller, _, _ := served(t)
	pack := bus.Message{Name: "Pack", Args: []any{2, parcel{ID: 4, To: "ann"}}}
	got, err := caller.Call(t.Context(), till, pack, reflect.TypeFor[parcel]())
	if want := (parcel{ID: 8, To: "ann"}); got != want || err != nil {
		t.Fatalf("Call = %#v, %v; want %#v", got, err, want)
	}
	if got, err := caller.Call(t.Context(), till, pack, nil); got != nil || err != nil {
		t.Fatalf("Call without a result type = %v, %v; want no value", got, err)
	}
}

func TestNetwork_Call_handlerErrorKeepsTextAndValue(t *testing.T) {
	caller, _, _ := served(t)
	got, err := caller.Call(t.Context(), till, bus.Message{Name: "Audit", Args: nil}, reflect.TypeFor[int]())
	if got != 3 || err == nil || err.Error() != "overdrawn" {
		t.Fatalf("Call = %v, %v; want 3 beside the error with the handler's text", got, err)
	}
}

func TestNetwork_Call_errorsOfBusKeepIdentity(t *testing.T) {
	caller, _, _ := served(t)
	for name, c := range map[string]struct {
		to   bus.PID
		m    bus.Message
		want error
		text string
	}{
		"no such process": {bus.PID{Node: "shop", ID: 9}, bus.Message{Name: "Audit", Args: nil}, bus.ErrNoProcess, "bus: call Audit on <shop.9>: shop: Audit on <shop.9>: no process"},
		"the zero PID":    {bus.PID{}, bus.Message{Name: "Audit", Args: nil}, bus.ErrNoProcess, "bus: call Audit on <.0>: no process"},
		"no such method":  {till, bus.Message{Name: "Close", Args: nil}, bus.ErrBadCall, "bus: call Close on <shop.1>: shop: the call does not fit the process: the till has no method Close"},
		"too few arguments": {till, bus.Message{Name: "Pack", Args: []any{2}}, bus.ErrBadCall,
			"bus: call Pack on <shop.1>: the call does not fit the process: decode Pack: it takes 2 arguments, not 1"},
	} {
		_, err := caller.Call(t.Context(), c.to, c.m, nil)
		if !errors.Is(err, c.want) || err.Error() != c.text {
			t.Errorf("%s: Call = %v; want %q, which is %v", name, err, c.text, c.want)
		}
	}
	if _, err := caller.Call(t.Context(), till, bus.Message{Name: "Note", Args: []any{func() {}}}, nil); err == nil {
		t.Error("Call with a func as argument returned no error")
	}
}

func TestNetwork_Call_endsWithContextWhenNodeIsAbsent(t *testing.T) {
	caller, _, stop := served(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	_, err := caller.Call(ctx, bus.PID{Node: "closed", ID: 1}, bus.Message{Name: "Audit", Args: nil}, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Call to a node that nobody serves = %v; want the deadline's error", err)
	}
	stop()
	if _, err := caller.Call(ctx, till, bus.Message{Name: "Audit", Args: nil}, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Call after the node's stop = %v; want the deadline's error", err)
	}
}

func TestNetwork_Call_handlerEndsWhenCallerStopsWaiting(t *testing.T) {
	caller, s, _ := served(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	_, _ = caller.Call(ctx, till, bus.Message{Name: "Hold", Args: nil}, nil)
	select {
	case err := <-s.left:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("the handler's context ended with %v; want the deadline's error", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the handler still waits 2 s after its caller left")
	}
}

func TestNetwork_Call_lateReplyReachesNoLaterCall(t *testing.T) {
	caller, s, _ := served(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := caller.Call(ctx, till, bus.Message{Name: "Hold", Args: nil}, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Call of a handler that waits = %v; want the deadline's error", err)
	}
	close(s.held) // a Hold that still runs replies now, after its caller left
	got, err := caller.Call(t.Context(), till, bus.Message{Name: "Audit", Args: nil}, reflect.TypeFor[int]())
	if got != 3 || err == nil || err.Error() != "overdrawn" {
		t.Fatalf("the next Call = %v, %v; want its own result 3 and error", got, err)
	}
}

func TestNetwork_Send_reachesProcess(t *testing.T) {
	caller, s, stop := served(t)
	if err := caller.Send(till, bus.Message{Name: "Note", Args: []any{"late"}}); err != nil {
		t.Fatal(err)
	}
	if got := s.noted(); len(got) != 1 || got[0] != "Note[late]" {
		t.Fatalf("the shop took %v; want the one note", got)
	}
	stop()
	if err := caller.Send(till, bus.Message{Name: "Note", Args: []any{"later"}}); err != nil || len(s.noted()) != 1 {
		t.Fatalf("Send after stop = %v with the notes %v; want no error and no new note", err, s.noted())
	}
	if err := caller.Send(bus.PID{}, bus.Message{Name: "Note", Args: nil}); !errors.Is(err, bus.ErrNoProcess) {
		t.Fatalf("Send to the zero PID = %v; want ErrNoProcess", err)
	}
}

func TestLocal_Call_errNoProcess(t *testing.T) {
	local := bus.Local()
	stop, err := local.Serve("shop", new(shop))
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if _, err := local.Call(t.Context(), till, bus.Message{Name: "Audit", Args: nil}, nil); !errors.Is(err, bus.ErrNoProcess) {
		t.Errorf("Call = %v; want ErrNoProcess, since a local bus reaches no other node", err)
	}
	if err := local.Send(till, bus.Message{Name: "Note", Args: nil}); !errors.Is(err, bus.ErrNoProcess) {
		t.Errorf("Send = %v; want ErrNoProcess", err)
	}
}
