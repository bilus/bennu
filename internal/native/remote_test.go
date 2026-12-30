package native_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

// courier is an actor whose handler takes a value without a JSON form.
type courier struct {
	actor.Actor
}

func (*courier) Carry(_ livectx.Ctx, done chan struct{}) error {
	close(done)
	return nil
}

var errNoParcel = errors.New("the courier holds no parcel")

// Deliver is a handler whose only result is an error.
func (*courier) Deliver(_ livectx.Ctx, parcels int) error {
	if parcels == 0 {
		return errNoParcel
	}
	return nil
}

// quietTransport counts the payloads that a system publishes and delivers none.
type quietTransport struct {
	published int
}

func (q *quietTransport) Publish(string, []byte) error {
	q.published++
	return nil
}

func (*quietTransport) Subscribe(string, func([]byte)) (func(), error) { return func() {}, nil }

// spawned starts an actor of the factory's type in the system.
func spawned[T actor.HasActor](t *testing.T, sys *native.ActorSystem, factory func() (*T, error)) actorsys.PID {
	t.Helper()
	spec, err := actor.NewSpec[livectx.Ctx](factory)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := sys.Spawn(spec)
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

func newTally() (*tally, error) { return &tally{Actor: actor.Actor{}, sum: 0}, nil }

func newCourier() (*courier, error) { return &courier{Actor: actor.Actor{}}, nil }

// add is a call of the tally's Add with the type of its reply.
func add(n int) actorsys.Message {
	return actorsys.Message{Name: "Add", Args: []any{n}, ResultType: reflect.TypeFor[int]()}
}

func TestActorSystem_Call_reachesActorOfAnotherSystem(t *testing.T) {
	here, there := twoSystems(t)
	far := spawned(t, there, newTally)
	if got, err := here.Call(t.Context(), far, add(2)); got != 2 || err != nil {
		t.Fatalf("Call = %v (%T), %v; want the int 2", got, got, err)
	}
	if got, err := here.Call(t.Context(), far, add(3)); got != 5 || err != nil {
		t.Fatalf("second Call = %v, %v; want 5 from the same actor", got, err)
	}
}

func TestActorSystem_Call_reachesViewOfAnotherSystem(t *testing.T) {
	here, there := twoSystems(t)
	view := there.RegisterView(new(listener))
	added := actorsys.Message{Name: "Added", Args: []any{5}, ResultType: reflect.TypeFor[string]()}
	if got, err := here.Call(t.Context(), view, added); got != "reply to Added" || err != nil {
		t.Fatalf("Call = %v, %v; want the view's reply", got, err)
	}
}

func TestActorSystem_Call_errorsOfAnotherSystemKeepIdentity(t *testing.T) {
	here, there := twoSystems(t)
	far := spawned(t, there, newTally)
	view := there.RegisterView(new(listener))
	there.UnregisterView(view)
	for name, call := range map[string]struct {
		to   actorsys.PID
		m    actorsys.Message
		want error
	}{
		"ended view":     {view, add(1), actorsys.ErrNoProcess},
		"zero PID":       {actorsys.PID{}, add(1), actorsys.ErrNoProcess},
		"unknown method": {far, actorsys.Message{Name: "Sub", Args: nil}, bus.ErrBadCall},
		"other argument": {far, actorsys.Message{Name: "Add", Args: []any{"one"}}, bus.ErrBadCall},
	} {
		if _, err := here.Call(t.Context(), call.to, call.m); !errors.Is(err, call.want) {
			t.Errorf("%s: Call = %v; want %v", name, err, call.want)
		}
	}
}

func TestActorSystem_Call_errBadCallOnSameNode(t *testing.T) {
	sys, _ := twoSystems(t)
	near := spawned(t, sys, newTally)
	for name, m := range map[string]actorsys.Message{
		"unknown method":   {Name: "Sub", Args: nil},
		"other argument":   {Name: "Add", Args: []any{"one"}},
		"missing argument": {Name: "Add", Args: nil},
	} {
		if _, err := sys.Call(t.Context(), near, m); !errors.Is(err, bus.ErrBadCall) {
			t.Errorf("%s: Call = %v; want ErrBadCall", name, err)
		}
	}
}

func TestActorSystem_Cast_errBadCallOnSameNodeAlone(t *testing.T) {
	here, there := twoSystems(t)
	unknown := actorsys.Message{Name: "Sub", Args: nil}
	if err := here.Cast(t.Context(), spawned(t, here, newTally), unknown); !errors.Is(err, bus.ErrBadCall) {
		t.Errorf("Cast on the same node = %v; want ErrBadCall", err)
	}
	if err := here.Cast(t.Context(), spawned(t, there, newTally), unknown); err != nil {
		t.Errorf("Cast to another node = %v; want nil, since a cast does not wait for that node", err)
	}
}

func TestActorSystem_Call_endsWithContextForAbsentNode(t *testing.T) {
	here, _ := twoSystems(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	_, err := here.Call(ctx, actorsys.PID{Node: "nowhere", ID: 1}, add(1))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Call = %v; want the deadline's error", err)
	}
}

func TestActorSystem_Call_localPIDStaysOffTheBus(t *testing.T) {
	transport := &quietTransport{published: 0}
	sys := systemOn(t, bus.Network(transport))
	near := spawned(t, sys, newTally)
	if got, err := sys.Call(t.Context(), near, add(2)); got != 2 || err != nil {
		t.Fatalf("Call = %v, %v; want 2", got, err)
	}
	if err := sys.Cast(t.Context(), near, actorsys.Message{Name: "Note", Args: []any{1}}); err != nil {
		t.Fatal(err)
	}
	if transport.published != 0 {
		t.Fatalf("the system published %d payloads for its own process; want none", transport.published)
	}
}

func TestActorSystem_Call_valueWithoutJSONFormWorksLocallyAndFailsRemotely(t *testing.T) {
	here, there := twoSystems(t)
	near, far := spawned(t, here, newCourier), spawned(t, there, newCourier)
	done := make(chan struct{})
	if _, err := here.Call(t.Context(), near, actorsys.Message{Name: "Carry", Args: []any{done}}); err != nil {
		t.Fatalf("local Call = %v; want the channel to arrive as it is", err)
	}
	<-done
	_, err := here.Call(t.Context(), far, actorsys.Message{Name: "Carry", Args: []any{make(chan struct{})}})
	if err == nil || errors.Is(err, t.Context().Err()) {
		t.Fatalf("Call on another system = %v; want the error of the argument without a JSON form", err)
	}
}

func TestActorSystem_Cast_reachesActorOfAnotherSystem(t *testing.T) {
	here, there := twoSystems(t)
	far := spawned(t, there, newTally)
	if err := here.Cast(t.Context(), far, actorsys.Message{Name: "Note", Args: []any{4}}); err != nil {
		t.Fatal(err)
	}
	if got, err := here.Call(t.Context(), far, add(1)); got != 5 || err != nil {
		t.Fatalf("Call after Cast = %v, %v; want 5, the note and the addition", got, err)
	}
}

func TestActorSystem_Call_returnsErrorOfHandlerWithErrorAloneOfAnotherSystem(t *testing.T) {
	here, there := twoSystems(t)
	far := spawned(t, there, newCourier)
	deliver := func(parcels int) actorsys.Message {
		return actorsys.Message{Name: "Deliver", Args: []any{parcels}, ResultType: reflect.TypeFor[any]()}
	}
	if got, err := here.Call(t.Context(), far, deliver(1)); got != nil || err != nil {
		t.Fatalf("Call = %v, %v; want no value and no error", got, err)
	}
	_, err := here.Call(t.Context(), far, deliver(0))
	if err == nil || !strings.HasSuffix(err.Error(), errNoParcel.Error()) {
		t.Fatalf("Call = %v; want the text of the handler's error", err)
	}
}

func TestActorSystem_Call_runsHandlerWithoutResultOfAnotherSystem(t *testing.T) {
	here, there := twoSystems(t)
	far := spawned(t, there, newTally)
	if got, err := here.Call(t.Context(), far, actorsys.Message{Name: "Note", Args: []any{4}}); got != nil || err != nil {
		t.Fatalf("Call = %v, %v; want no value and no error", got, err)
	}
	if got, err := here.Call(t.Context(), far, add(1)); got != 5 || err != nil {
		t.Fatalf("Call after Note = %v, %v; want 5", got, err)
	}
}
