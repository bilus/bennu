package bennu_test

import (
	"testing"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/actortest"
	"github.com/bilus/bennu/internal/registrytest"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

// twoReplicas returns two apps that share their messages and their actors' names.
func twoReplicas(t *testing.T) (here, there bennu.App) {
	t.Helper()
	transport, store := test.NewTransport(), registrytest.NewStore()
	here = newApp(t, bennu.WithBus(bus.Network(transport)), bennu.WithRegistry(bus.NetworkRegistry(store)))
	there = newApp(t, bennu.WithBus(bus.Network(transport.Peer())), bennu.WithRegistry(bus.NetworkRegistry(store)))
	return here, there
}

func TestSpawnNamed_oneActorAcrossReplicas(t *testing.T) {
	here, there := twoReplicas(t)
	first, started, err := hireTally(t, there, "a")
	if err != nil || !started {
		t.Fatalf("the first SpawnNamed = %v, %v, %v; want a started tally", first, started, err)
	}
	again, started, err := hireTally(t, here, "a")
	if err != nil || started || again != first {
		t.Fatalf("SpawnNamed in the other replica = %v, %v, %v; want %v and no start", again, started, err, first)
	}
	for i, call := range []struct {
		app bennu.App
		ref actortest.TallyRef
	}{{app: there, ref: first}, {app: here, ref: again}} {
		if total, err := call.ref.Add(call.app.Ctx(t.Context()), 1); total != i+1 || err != nil {
			t.Fatalf("call %d = %v, %v; want the sum of both replicas", i+1, total, err)
		}
	}
	if err := bennu.Kill(there.Ctx(t.Context()), first.PID); err != nil {
		t.Fatal(err)
	}
	test.AssertEventually(t, func() bool {
		_, running, err := bennu.Whereis[actortest.TallyRef](here.Ctx(t.Context()), "a")
		return err == nil && !running
	}, "the name to be free in the other replica")
	if next, started, err := hireTally(t, here, "a"); err != nil || !started {
		t.Fatalf("SpawnNamed after the tally's end = %v, %v, %v; want a new tally", next, started, err)
	}
}
