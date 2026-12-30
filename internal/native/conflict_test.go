package native_test

import (
	"errors"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

// disputed is a registry whose test reports a name conflict to the node that joined.
type disputed struct {
	bus.Registry

	report func(bus.NameConflict)
}

func (d *disputed) Join(node string, lost func(bus.NameConflict)) (func(), error) {
	d.report = lost
	return d.Registry.Join(node, lost) //nolint:wrapcheck // the test reads the error as it is
}

// systemWithDisputes returns an actor system and the registry that reports conflicts to it.
func systemWithDisputes(t *testing.T) (*native.ActorSystem, *disputed) {
	t.Helper()
	names := &disputed{Registry: bus.LocalRegistry(), report: nil}
	sys, err := native.NewActorSystemWith(bus.Local(), names)
	if err != nil {
		t.Fatal(err)
	}
	return sys, names
}

// keeper is an actor that stays after it lost its name, and passes the conflict to its test.
type keeper struct {
	actor.Actor

	lost chan bus.NameConflict
}

func (k *keeper) OnActorNameConflict(_ livectx.Ctx, conflict bus.NameConflict) { k.lost <- conflict }

func (k *keeper) Alive(livectx.Ctx) (bool, error) { return true, nil }

func TestActorSystem_SpawnNamed_conflictEndsActor(t *testing.T) {
	sys, names := systemWithDisputes(t)
	pid, err := sys.SpawnNamed(t.Context(), new(workshop).spec(t), "meter/1")
	if err != nil {
		t.Fatal(err)
	}
	names.report(bus.NameConflict{Name: "meter/1", Loser: pid, Winner: actorsys.PID{Node: "far", ID: 7}})
	assertFree(t, sys, "meter/1")
	if _, err := sys.Call(t.Context(), pid, add(1)); !errors.Is(err, actorsys.ErrNoProcess) {
		t.Fatalf("a call to the actor that lost its name = %v; want ErrNoProcess", err)
	}
}

func TestActorSystem_SpawnNamed_conflictReachesOwnHandler(t *testing.T) {
	sys, names := systemWithDisputes(t)
	lost := make(chan bus.NameConflict, 1)
	spec, err := actor.NewSpec[livectx.Ctx](func() (*keeper, error) { return &keeper{Actor: actor.Actor{}, lost: lost}, nil })
	if err != nil {
		t.Fatal(err)
	}
	pid, err := sys.SpawnNamed(t.Context(), spec, "keeper/1")
	if err != nil {
		t.Fatal(err)
	}
	conflict := bus.NameConflict{Name: "keeper/1", Loser: pid, Winner: actorsys.PID{Node: "far", ID: 7}}
	names.report(conflict)
	select {
	case got := <-lost:
		if got != conflict {
			t.Fatalf("the handler got %v; want %v", got, conflict)
		}
	case <-time.After(time.Second):
		t.Fatal("the handler got no conflict within a second")
	}
	if alive, err := sys.Call(t.Context(), pid, actorsys.Message{Name: "Alive", Args: nil}); alive != true || err != nil {
		t.Fatalf("a call after the conflict = %v, %v; want an actor that stayed", alive, err)
	}
}

func TestActorSystem_conflictForEndedActor(t *testing.T) {
	sys, names := systemWithDisputes(t)
	pid, err := sys.SpawnNamed(t.Context(), new(workshop).spec(t), "meter/1")
	if err != nil {
		t.Fatal(err)
	}
	if err := sys.Kill(pid); err != nil {
		t.Fatal(err)
	}
	assertFree(t, sys, "meter/1")
	names.report(bus.NameConflict{Name: "meter/1", Loser: pid, Winner: actorsys.PID{Node: "far", ID: 7}})
	if _, err := sys.SpawnNamed(t.Context(), new(workshop).spec(t), "meter/1"); err != nil {
		t.Fatalf("SpawnNamed after a conflict for an ended actor = %v", err)
	}
}
