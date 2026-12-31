package native_test

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
	testregistry "github.com/bilus/bennu/test/registry"
)

// Three nodes spawn and kill the actors of a few names; at each moment a name has one actor at most.
func TestActorSystem_SpawnNamed_nameMustBeUnique(t *testing.T) {
	const nodes, callers, rounds = 3, 4, 50
	store, transport := testregistry.NewStore(), test.NewTransport()
	var running [2]atomic.Int64 // the started actors per name whose Kill has not begun
	actors := []string{"meter/1", "meter/2"}
	systems := make([]*native.ActorSystem, 0, nodes)
	for range nodes {
		sys, err := native.NewActorSystemWith(bus.Network(transport.Peer()), bus.NetworkRegistry(store))
		if err != nil {
			t.Fatal(err)
		}
		systems = append(systems, sys)
	}
	var starts atomic.Int64
	var wg sync.WaitGroup
	for _, sys := range systems {
		for range callers {
			wg.Go(func() {
				spec := new(workshop).spec(t)
				for round := range rounds {
					n := round % len(actors)
					pid, started, err := sys.SpawnNamed(t.Context(), spec, actors[n])
					if err != nil {
						t.Error(err)
						return
					}
					if !started {
						continue
					}
					starts.Add(1)
					if got := running[n].Add(1); got != 1 {
						t.Errorf("%d actors ran as %s at once", got, actors[n])
					}
					if sum, err := sys.Call(t.Context(), pid, add(1)); sum != 1 || err != nil {
						t.Errorf("the first call to a new actor = %v, %v; want 1", sum, err)
					}
					running[n].Add(-1)
					if err := sys.Kill(pid); err != nil {
						t.Error(err)
					}
				}
			})
		}
	}
	wg.Wait()
	if starts.Load() < 2 {
		t.Fatalf("%d actors started; want one per name at least", starts.Load())
	}
	for _, sys := range systems {
		for _, name := range actors {
			assertFree(t, sys, name)
		}
		if err := sys.Stop(); err != nil {
			t.Error(err)
		}
	}
	if !store.IsEmpty() {
		t.Error("the store has a node or a name after every node has left")
	}
	if _, held, err := systems[0].Whereis(t.Context(), actor.SpecName[meter](), "meter/1"); held || err == nil {
		t.Fatalf("Whereis in a stopped system = %v, %v; want an error", held, err)
	}
}
