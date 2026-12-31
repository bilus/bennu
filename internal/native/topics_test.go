package native_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

// listener is a view's process that keeps the calls it takes; a full one takes none.
type listener struct {
	full  bool
	calls []string
	// causes holds the cause of each message in calls, by the same index.
	causes []bus.Cause  //exhaustruct:optional
	self   actorsys.PID //exhaustruct:optional
	// onDeliver, when set, runs inside each Deliver.
	onDeliver func() //exhaustruct:optional
}

func (l *listener) String() string { return l.self.String() }

func (l *listener) Cast(_ context.Context, m actorsys.Message) error {
	if !l.Deliver(m) {
		return errListenerFull
	}
	return nil
}

func (l *listener) Deliver(m actorsys.Message) bool {
	if l.full {
		return false
	}
	if l.onDeliver != nil {
		l.onDeliver()
	}
	l.calls = append(l.calls, fmt.Sprint(m.Name, m.Args))
	l.causes = append(l.causes, m.Cause)
	return true
}

// Call replies with the message's name, as a view's handler would.
func (l *listener) Call(_ context.Context, m actorsys.Message) (any, error) {
	return "reply to " + m.Name, nil
}

// Params returns the parameters of the cart's methods, as a view's state would name them.
func (l *listener) Params(method string) ([]reflect.Type, bool) {
	params, ok := cartEvents[method]
	return params, ok
}

var errListenerFull = errors.New("the listener is full")

var (
	added = actorsys.TopicAddress{Type: "shop.CartEvents", Name: "c1"}
	// cartEvents holds the parameters of the topic's methods Added(int64) and Started(actorsys.PID).
	cartEvents = map[string][]reflect.Type{"Added": {reflect.TypeFor[int64]()}, "Started": {reflect.TypeFor[actorsys.PID]()}}
	other      = actorsys.TopicAddress{Type: "shop.CartEvents", Name: "c2"}
)

// subscribe registers each listener as a view, subscribes it to the topic and returns the views' PIDs.
func subscribe(t *testing.T, s *native.ActorSystem, topic actorsys.TopicAddress, listeners ...*listener) []actorsys.PID {
	t.Helper()
	views := make([]actorsys.PID, 0, len(listeners))
	for _, l := range listeners {
		view := s.RegisterView(l)
		if err := s.Subscribe(bus.NewTopic(topic, cartEvents), view); err != nil {
			t.Fatal(err)
		}
		views = append(views, view)
	}
	return views
}

func TestActorSystem_Broadcast_reachesSubscribersOfTopicAlone(t *testing.T) {
	s := native.NewActorSystem()
	first, second, elsewhere := new(listener), new(listener), new(listener)
	views := subscribe(t, s, added, first, second)
	subscribe(t, s, other, elsewhere)
	// NOTE: A subscriber calls the system while it takes a message, as a view does that ends then.
	first.onDeliver = func() {
		if err := s.Subscribe(bus.NewTopic(added, nil), views[0]); err != nil {
			t.Errorf("a subscribe during the delivery: %v", err)
		}
	}
	if err := s.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}}); err != nil {
		t.Fatal(err)
	}
	want := []string{"Added[5]"}
	if !slices.Equal(first.calls, want) || !slices.Equal(second.calls, want) || len(elsewhere.calls) != 0 {
		t.Fatalf("the listeners took %v, %v and %v; want %v twice and none", first.calls, second.calls, elsewhere.calls, want)
	}
}

func TestActorSystem_Broadcast_noErrorWithoutSubscribers(t *testing.T) {
	if err := native.NewActorSystem().Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}}); err != nil {
		t.Fatalf("Broadcast = %v; want no error", err)
	}
}

func TestActorSystem_Broadcast_reachesSubscriberBesideFullOne(t *testing.T) {
	s := native.NewActorSystem()
	open, full := new(listener), &listener{full: true, calls: nil}
	subscribe(t, s, added, open, full)
	err := s.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}})
	if err != nil || len(open.calls) != 1 || len(full.calls) != 0 {
		t.Fatalf("Broadcast = %v with the calls %v and %v; want one call and none for the full listener", err, open.calls, full.calls)
	}
}

func TestActorSystem_Subscribe_idempotent(t *testing.T) {
	s := native.NewActorSystem()
	l := new(listener)
	if err := s.Subscribe(bus.NewTopic(added, nil), subscribe(t, s, added, l)[0]); err != nil {
		t.Fatal(err)
	}
	if err := s.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}}); err != nil || len(l.calls) != 1 {
		t.Fatalf("Broadcast = %v with the calls %v; want one call", err, l.calls)
	}
}

func TestActorSystem_UnregisterView_removesAllSubscriptions(t *testing.T) {
	s := native.NewActorSystem()
	leaving, staying := new(listener), new(listener)
	view := subscribe(t, s, added, leaving, staying)[0]
	if err := s.Subscribe(bus.NewTopic(other, nil), view); err != nil {
		t.Fatal(err)
	}
	s.UnregisterView(view)
	for _, topic := range []actorsys.TopicAddress{added, other} {
		if err := s.Broadcast(topic, actorsys.Message{Name: "Added", Args: []any{5}}); err != nil {
			t.Fatalf("Broadcast to %v = %v", topic, err)
		}
	}
	if len(leaving.calls) != 0 || len(staying.calls) != 1 {
		t.Fatalf("the listeners took %v and %v; want none and one call", leaving.calls, staying.calls)
	}
}

func TestActorSystem_Subscribe_errorOnInvalidTopicOrPID(t *testing.T) {
	s := native.NewActorSystemWithNode("n", bus.Local())
	gone := s.RegisterView(new(listener))
	s.UnregisterView(gone)
	for name, c := range map[string]struct {
		topic actorsys.TopicAddress
		sub   actorsys.PID
		want  string
	}{
		"no such view":     {added, at(9), "native: subscribe: no process <n.9>"},
		"a detached view":  {added, gone, "native: subscribe: no process <n.1>"},
		"no address":       {added, actorsys.PID{}, "native: subscribe: no process <.0>"},
		"topic of no type": {actorsys.TopicAddress{Type: "", Name: "c1"}, gone, "native: subscribe: the topic has no type"},
	} {
		if err := s.Subscribe(bus.NewTopic(c.topic, nil), c.sub); err == nil || err.Error() != c.want {
			t.Errorf("%s: Subscribe = %v; want %s", name, err, c.want)
		}
		s.UnregisterView(c.sub) // must not panic
	}
	if err := s.Broadcast(actorsys.TopicAddress{Type: "", Name: "c1"}, actorsys.Message{Name: "Added", Args: nil}); err == nil || err.Error() != "native: broadcast Added: the topic has no type" {
		t.Errorf("Broadcast = %v; want the error of a topic of no type", err)
	}
}

func TestActorSystem_RegisterView_nonZeroPID(t *testing.T) {
	s := native.NewActorSystem()
	if view := s.RegisterView(new(listener)); view.IsZero() {
		t.Fatalf("RegisterView returned the PID %v; want a PID that is not zero", view)
	}
}

func TestActorSystem_Cast_toView(t *testing.T) {
	s := native.NewActorSystem()
	open, full := &listener{full: false, calls: nil}, &listener{full: true, calls: nil}
	view, busy := s.RegisterView(open), s.RegisterView(full)
	full.self = busy
	rename := actorsys.Message{Name: "Renamed", Args: []any{"fresh"}}
	if err := s.Cast(t.Context(), view, rename); err != nil || !slices.Equal(open.calls, []string{"Renamed[fresh]"}) {
		t.Fatalf("Cast = %v, the view took %v; want the one message", err, open.calls)
	}
	want := "native: cast Renamed to " + busy.String() + ": the listener is full"
	if err := s.Cast(t.Context(), busy, rename); err == nil || err.Error() != want {
		t.Fatalf("Cast to a full view = %v; want %q", err, want)
	}
	if got, err := s.Call(t.Context(), view, rename); got != "reply to Renamed" || err != nil {
		t.Fatalf("Call = %v, %v; want the view's reply", got, err)
	}
}
