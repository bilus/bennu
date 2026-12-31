package native_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

// disputed is a registry whose test takes a name away from the process that holds it.
type disputed struct {
	bus.Registry

	report func(bus.NameConflict)
	mu     sync.Mutex         //exhaustruct:optional
	keys   map[bus.PID]string // the name that each process registered
}

func (d *disputed) Join(node string, onConflict func(bus.NameConflict)) (func(), error) {
	d.report = onConflict
	return d.Registry.Join(node, onConflict) //nolint:wrapcheck // the test reads the error as it is
}

func (d *disputed) Register(ctx context.Context, name string, pid bus.PID) (bus.PID, error) {
	d.mu.Lock()
	d.keys[pid] = name
	d.mu.Unlock()
	return d.Registry.Register(ctx, name, pid) //nolint:wrapcheck // the test reads the error as it is
}

// take tells the node that the process far away took the name of loser.
func (d *disputed) take(loser bus.PID) {
	d.mu.Lock()
	name := d.keys[loser]
	d.mu.Unlock()
	d.report(bus.NameConflict{Name: name, Loser: loser, Winner: far})
}

// far is a process of another node.
var far = actorsys.PID{Node: "far", ID: 7}

// keeperSpec returns the spec of keepers that pass each conflict to conflicts.
func keeperSpec(t *testing.T, conflicts chan bus.NameConflict) actor.Spec {
	t.Helper()
	spec, err := actor.NewSpec[livectx.Ctx](func() (*keeper, error) { return &keeper{Actor: actor.Actor{}, conflicts: conflicts}, nil })
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

// systemWithDisputes returns an actor system and the registry that reports conflicts to it.
func systemWithDisputes(t *testing.T) (*native.ActorSystem, *disputed) {
	t.Helper()
	names := &disputed{Registry: bus.LocalRegistry(), report: nil, keys: map[bus.PID]string{}}
	sys, err := native.NewActorSystemWith(bus.Local(), names)
	if err != nil {
		t.Fatal(err)
	}
	return sys, names
}

// keeper is an actor that stays after it lost its name, and passes the conflict to its test.
type keeper struct {
	actor.Actor

	conflicts chan bus.NameConflict
}

func (k *keeper) OnActorNameConflict(_ livectx.Ctx, conflict bus.NameConflict) {
	k.conflicts <- conflict
}

func (k *keeper) Alive(livectx.Ctx) (bool, error) { return true, nil }

func TestActorSystem_SpawnNamed_conflictEndsActor(t *testing.T) {
	sys, names := systemWithDisputes(t)
	pid, _, err := sys.SpawnNamed(t.Context(), new(workshop).spec(t), "meter/1")
	if err != nil {
		t.Fatal(err)
	}
	names.take(pid)
	assertFree(t, sys, "meter/1")
	if _, err := sys.Call(t.Context(), pid, add(1)); !errors.Is(err, actorsys.ErrNoProcess) {
		t.Fatalf("a call to the actor that lost its name = %v; want ErrNoProcess", err)
	}
}

func TestActorSystem_SpawnNamed_conflictReachesOwnHandler(t *testing.T) {
	sys, names := systemWithDisputes(t)
	conflicts := make(chan bus.NameConflict, 1)
	pid, _, err := sys.SpawnNamed(t.Context(), keeperSpec(t, conflicts), "keeper/1")
	if err != nil {
		t.Fatal(err)
	}
	// The handler gets the name of the spawn, not the name that the registry holds.
	conflict := bus.NameConflict{Name: "keeper/1", Loser: pid, Winner: far}
	names.take(pid)
	select {
	case got := <-conflicts:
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
	pid, _, err := sys.SpawnNamed(t.Context(), new(workshop).spec(t), "meter/1")
	if err != nil {
		t.Fatal(err)
	}
	if err := sys.Kill(pid); err != nil {
		t.Fatal(err)
	}
	assertFree(t, sys, "meter/1")
	names.take(pid)
	if _, _, err := sys.SpawnNamed(t.Context(), new(workshop).spec(t), "meter/1"); err != nil {
		t.Fatalf("SpawnNamed after a conflict for an ended actor = %v", err)
	}
}
