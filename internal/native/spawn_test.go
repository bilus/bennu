package native_test

import (
	"errors"
	"testing"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

// bell is a spawned actor that subscribes in its Init and reports each ring.
type bell struct {
	actor.Actor

	rings chan actorsys.PID
	deaf  bool
}

var (
	chimes   = actorsys.TopicAddress{Type: "native_test.Chimes", Name: "noon"}
	errDeaf  = errors.New("the bell hears nothing")
	errNoOre = errors.New("no ore for a bell")
)

func (b *bell) Init(lv livectx.Ctx) error {
	if err := livectx.Subscribe(lv, bus.NewTopic(chimes, nil), b.PID()); err != nil {
		return err //nolint:wrapcheck // the test reads the error as it is
	}
	if b.deaf {
		return errDeaf
	}
	return nil
}

func (b *bell) Ring(livectx.Ctx) { b.rings <- b.PID() }

func cast(t *testing.T, factory func() (*bell, error)) actor.Spec {
	t.Helper()
	spec, err := actor.NewSpec[livectx.Ctx](factory)
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func TestActorSystem_Spawn_returnsAfterInit(t *testing.T) {
	sys, rings := native.NewActorSystem(), make(chan actorsys.PID, 2)
	spec := cast(t, func() (*bell, error) {
		return &bell{Actor: actor.Actor{}, rings: rings, deaf: false}, nil
	})
	first, err := sys.Spawn(spec)
	if err != nil || first.IsZero() {
		t.Fatalf("Spawn = %v, %v; want a PID", first, err)
	}
	if err := sys.Broadcast(chimes, actorsys.Message{Name: "Ring", Args: nil}); err != nil {
		t.Fatal(err)
	}
	// NOTE: The actor rings because Init has subscribed it before Spawn returned.
	if rang := <-rings; rang != first {
		t.Fatalf("the actor %v rang; want %v, the PID that Spawn returned", rang, first)
	}
	second, err := sys.Spawn(spec)
	if err != nil || second == first {
		t.Fatalf("a second Spawn = %v, %v; want another PID than %v", second, err, first)
	}
	if err := sys.Broadcast(chimes, actorsys.Message{Name: "Ring", Args: nil}); err != nil {
		t.Fatal(err)
	}
	if a, b := <-rings, <-rings; a == b || (a != first && a != second) || (b != first && b != second) {
		t.Fatalf("the actors %v and %v rang; want %v and %v", a, b, first, second)
	}
}

func TestActorSystem_Spawn_noSubscriberAfterFailedInit(t *testing.T) {
	metered := &meteredBus{Bus: bus.Local(), open: 0}
	sys := native.NewActorSystemWith(metered)
	factories := map[string]func() (*bell, error){
		"a failed factory": func() (*bell, error) { return nil, errNoOre },
		"a failed Init": func() (*bell, error) {
			return &bell{Actor: actor.Actor{}, rings: nil, deaf: true}, nil
		},
	}
	wants := map[string]error{"a failed factory": errNoOre, "a failed Init": errDeaf}
	for name, factory := range factories {
		pid, err := sys.Spawn(cast(t, factory))
		if !errors.Is(err, wants[name]) || !pid.IsZero() {
			t.Errorf("%s: Spawn = %v, %v; want the zero PID and %v", name, pid, err, wants[name])
		}
		// NOTE: The system holds a subscription at its bus for each topic with a subscriber.
		if metered.open != 0 {
			t.Errorf("%s: the system holds %d subscriptions at its bus; want 0", name, metered.open)
		}
	}
}


func TestNewActorSystem_nodesDiffer(t *testing.T) {
	first, second := native.NewActorSystem().RegisterView(new(listener)), native.NewActorSystem().RegisterView(new(listener))
	if first.Node == "" || first.Node == second.Node || first.ID != second.ID {
		t.Fatalf("the first views of two systems are %v and %v; want the same ID on two named nodes", first, second)
	}
}
