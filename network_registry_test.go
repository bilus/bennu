package bennu_test

import (
	"errors"
	"testing"

	"github.com/bilus/bennu"
	testactor "github.com/bilus/bennu/internal/test/actor"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
	testregistry "github.com/bilus/bennu/test/registry"
)

// twoReplicas returns two apps that share their messages and their actors' names.
func twoReplicas(t *testing.T) (here, there bennu.App) {
	t.Helper()
	transport, store := test.NewTransport(), testregistry.NewStore()
	here = newApp(t, bennu.WithBus(bus.Network(transport)), bennu.WithRegistry(bus.NetworkRegistry(store)))
	there = newApp(t, bennu.WithBus(bus.Network(transport.Peer())), bennu.WithRegistry(bus.NetworkRegistry(store)))
	return here, there
}

func TestSpawnNamed_nameMustBeUnique(t *testing.T) {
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
		ref testactor.TallyRef
	}{{app: there, ref: first}, {app: here, ref: again}} {
		if total, err := call.ref.Add(call.app.Ctx(t.Context()), 1); total != i+1 || err != nil {
			t.Fatalf("call %d = %v, %v; want the sum of both replicas", i+1, total, err)
		}
	}
	if err := bennu.Kill(there.Ctx(t.Context()), first.PID); err != nil {
		t.Fatal(err)
	}
	test.AssertEventually(t, func() bool {
		_, running, err := bennu.Whereis[testactor.TallyRef](here.Ctx(t.Context()), "a")
		return err == nil && !running
	}, "the name to be free in the other replica")
	if next, started, err := hireTally(t, here, "a"); err != nil || !started {
		t.Fatalf("SpawnNamed after the tally's end = %v, %v, %v; want a new tally", next, started, err)
	}
}

// replicaThatExpires returns two replicas and a function that cuts there off from the registry's store.
// The store loses the record of its node then, as it does after some time without a refresh.
func replicaThatExpires(t *testing.T) (here, there bennu.App, expire func(node string) (reconnect func())) {
	t.Helper()
	transport, store := test.NewTransport(), testregistry.NewStore()
	network := testregistry.NewBadNetworkStore(store)
	here = newApp(t, bennu.WithBus(bus.Network(transport)), bennu.WithRegistry(bus.NetworkRegistry(store)))
	there = newApp(t, bennu.WithBus(bus.Network(transport.Peer())), bennu.WithRegistry(bus.NetworkRegistry(network)))
	return here, there, func(node string) func() {
		network.CutOff()
		if err := store.RemoveNode(t.Context(), node); err != nil {
			t.Fatal(err)
		}
		return network.Reconnect
	}
}

func TestSpawnNamed_crashedReplica(t *testing.T) {
	here, there, crash := replicaThatExpires(t)
	tally, _, err := hireTally(t, there, "a")
	if err != nil {
		t.Fatal(err)
	}
	if found, started, err := hireTally(t, here, "a"); found != tally || started || err != nil {
		t.Fatalf("SpawnNamed beside the other replica's tally = %v, %v, %v; want %v", found, started, err, tally)
	}
	lv := here.Ctx(t.Context())
	if total, err := tally.Add(lv, 5); total != 5 || err != nil {
		t.Fatalf("Add before the crash = %v, %v; want 5", total, err)
	}
	crash(tally.PID.Node)
	test.AssertEventually(t, func() bool {
		_, err := tally.Total(lv)
		return errors.Is(err, bennu.ErrNoProcess)
	}, "ErrNoProcess for the tally of the crashed replica")
	next, started, err := hireTally(t, here, "a")
	if err != nil || !started || next.PID.Node == tally.PID.Node {
		t.Fatalf("SpawnNamed after the crash = %v, %v, %v; want a new tally of this replica", next, started, err)
	}
	if total, err := tally.Add(lv, 1); total != 1 || err != nil {
		t.Fatalf("Add through the Ref from before the crash = %v, %v; want 1 from the new tally", total, err)
	}
}

func TestSpawnNamed_returnedReplica(t *testing.T) {
	here, there, expire := replicaThatExpires(t)
	old, _, err := hireTally(t, there, "a")
	if err != nil {
		t.Fatal(err)
	}
	reconnect := expire(old.PID.Node)
	var next testactor.TallyRef
	test.AssertEventually(t, func() bool {
		ref, started, err := hireTally(t, here, "a")
		next = ref
		return started && err == nil
	}, "a new tally in place of the one that the store lost")
	reconnect()
	lv := there.Ctx(t.Context())
	test.AssertEventually(t, func() bool {
		_, err := testactor.TallyRef{PID: old.PID, Name: ""}.Total(lv)
		return errors.Is(err, bennu.ErrNoProcess)
	}, "the end of the tally that lost its name")
	if found, running, err := bennu.Whereis[testactor.TallyRef](lv, "a"); found != next || !running || err != nil {
		t.Fatalf("Whereis in the returned replica = %v, %v, %v; want %v", found, running, err, next)
	}
}
