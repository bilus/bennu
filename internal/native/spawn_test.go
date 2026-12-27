package native_test

import (
	"errors"
	"testing"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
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
	if err := livectx.Subscribe(lv, chimes, b.PID()); err != nil {
		return err //nolint:wrapcheck // the test reads the error as it is
	}
	if b.deaf {
		return errDeaf
	}
	return nil
}

func (b *bell) Ring(livectx.Ctx) { b.rings <- b.PID() }

func cast(t *testing.T, factory func(livectx.Ctx, string) (*bell, error)) actor.Spec {
	t.Helper()
	spec, err := actor.NewSpec(factory)
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func TestSpawnReturnsAfterInitAndEachSpawnStartsItsOwnActor(t *testing.T) {
	sys, rings := native.NewActorSystem(), make(chan actorsys.PID, 2)
	spec := cast(t, func(livectx.Ctx, string) (*bell, error) {
		return &bell{Actor: actor.Actor{}, rings: rings, deaf: false}, nil
	})
	first, err := sys.Spawn(spec)
	if err != nil || first.IsZero() {
		t.Fatalf("Spawn = %v, %v; want a PID", first, err)
	}
	if reached, _ := sys.Broadcast(chimes, actorsys.Message{Name: "Ring", Args: nil}); reached != 1 {
		t.Fatalf("a broadcast right after Spawn reached %d; want 1, since Init has subscribed", reached)
	}
	if rang := <-rings; rang != first {
		t.Fatalf("the actor %v rang; want %v, the PID that Spawn returned", rang, first)
	}
	second, err := sys.Spawn(spec)
	if err != nil || second == first {
		t.Fatalf("a second Spawn = %v, %v; want another PID than %v", second, err, first)
	}
	if reached, _ := sys.Broadcast(chimes, actorsys.Message{Name: "Ring", Args: nil}); reached != 2 {
		t.Fatalf("a broadcast after two Spawns reached %d; want 2", reached)
	}
}

func TestAFailedSpawnReturnsItsErrorAndLeavesNoSubscriber(t *testing.T) {
	sys := native.NewActorSystem()
	factories := map[string]func(livectx.Ctx, string) (*bell, error){
		"a failed factory": func(livectx.Ctx, string) (*bell, error) { return nil, errNoOre },
		"a failed Init": func(livectx.Ctx, string) (*bell, error) {
			return &bell{Actor: actor.Actor{}, rings: nil, deaf: true}, nil
		},
	}
	wants := map[string]error{"a failed factory": errNoOre, "a failed Init": errDeaf}
	for name, factory := range factories {
		pid, err := sys.Spawn(cast(t, factory))
		if !errors.Is(err, wants[name]) || !pid.IsZero() {
			t.Errorf("%s: Spawn = %v, %v; want the zero PID and %v", name, pid, err, wants[name])
		}
		if reached, _ := sys.Broadcast(chimes, actorsys.Message{Name: "Ring", Args: nil}); reached != 0 {
			t.Errorf("%s: a broadcast reached %d; want 0", name, reached)
		}
	}
}

func TestAPIDPrintsInAngleBrackets(t *testing.T) {
	if got := actorsys.PID(7).String(); got != "<7>" {
		t.Errorf("PID(7) = %s; want <7>", got)
	}
}
