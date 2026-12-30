package native_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

// workshop counts the runs of the factory that it hands to SpawnNamed.
type workshop struct {
	built atomic.Int64
	fail  error // the factory's error, nil for a factory that builds a meter
}

// spec returns the spec of the workshop's meters.
func (w *workshop) spec(t *testing.T) actor.Spec {
	t.Helper()
	spec, err := actor.NewSpec[livectx.Ctx](func() (*meter, error) {
		w.built.Add(1)
		if w.fail != nil {
			return nil, w.fail
		}
		return &meter{Actor: actor.Actor{}, ledger: new(ledger), sum: 0}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

// assertFree waits until no meter holds the name.
func assertFree(t *testing.T, sys *native.ActorSystem, name string) {
	t.Helper()
	test.AssertEventually(t, func() bool {
		_, held, err := sys.Whereis(t.Context(), actor.SpecName[meter](), name)
		return err == nil && !held
	}, "the free name %q", name)
}

func TestActorSystem_SpawnNamed_oneActorPerName(t *testing.T) {
	sys := native.NewActorSystem()
	w := new(workshop)
	first, started, err := sys.SpawnNamed(t.Context(), w.spec(t), "meter/1")
	if err != nil || !started {
		t.Fatalf("the first SpawnNamed = %v, %v, %v; want a started actor", first, started, err)
	}
	again, started, err := sys.SpawnNamed(t.Context(), w.spec(t), "meter/1")
	if err != nil || again != first || started {
		t.Fatalf("the second SpawnNamed = %v, %v, %v; want the first actor %v and no start", again, started, err, first)
	}
	other, _, err := sys.SpawnNamed(t.Context(), w.spec(t), "meter/2")
	if err != nil || other == first {
		t.Fatalf("SpawnNamed of another name = %v, %v; want another actor than %v", other, err, first)
	}
	if got := w.built.Load(); got != 2 {
		t.Fatalf("the factory ran %d times; want once per name", got)
	}
	if holder, held, err := sys.Whereis(t.Context(), actor.SpecName[meter](), "meter/1"); holder != first || !held || err != nil {
		t.Fatalf("Whereis = %v, %v, %v; want %v", holder, held, err, first)
	}
	if got, err := sys.Call(t.Context(), again, add(1)); got != 1 || err != nil {
		t.Fatalf("a call through the second PID = %v, %v; want 1", got, err)
	}
}

func TestActorSystem_SpawnNamed_oneActorAmongConcurrentCallers(t *testing.T) {
	sys := native.NewActorSystem()
	w := new(workshop)
	spec := w.spec(t)
	holders := make([]actorsys.PID, 50)
	var starts atomic.Int64
	var wg sync.WaitGroup
	for i := range holders {
		wg.Go(func() {
			pid, started, err := sys.SpawnNamed(t.Context(), spec, "meter/1")
			if err != nil {
				t.Error(err)
			}
			if started {
				starts.Add(1)
			}
			holders[i] = pid
		})
	}
	wg.Wait()
	if got := starts.Load(); got != 1 {
		t.Fatalf("%d callers got started; want the one whose factory ran", got)
	}
	for i, got := range holders {
		if got != holders[0] || got.IsZero() {
			t.Fatalf("caller %d got %v, and caller 0 got %v; want one actor for all", i, got, holders[0])
		}
	}
	if got := w.built.Load(); got != 1 {
		t.Fatalf("the factory ran %d times; want once", got)
	}
	// A caller that lost left no process behind: every PID but the holder's is unknown.
	soon, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if _, err := sys.Call(soon, actorsys.PID{Node: holders[0].Node, ID: holders[0].ID + 1}, add(1)); !errors.Is(err, actorsys.ErrNoProcess) {
		t.Fatalf("a call to a caller's unused PID = %v; want ErrNoProcess", err)
	}
}

func TestActorSystem_SpawnNamed_freesNameAfterFailedStart(t *testing.T) {
	sys := native.NewActorSystem()
	broken := &workshop{built: atomic.Int64{}, fail: errNoOre}
	if _, _, err := sys.SpawnNamed(t.Context(), broken.spec(t), "meter/1"); !errors.Is(err, errNoOre) {
		t.Fatalf("SpawnNamed = %v; want the factory's error", err)
	}
	assertFree(t, sys, "meter/1")
	if _, _, err := sys.SpawnNamed(t.Context(), new(workshop).spec(t), "meter/1"); err != nil {
		t.Fatalf("SpawnNamed after the failed start = %v", err)
	}
}

func TestActorSystem_SpawnNamed_freesNameWhenActorEnds(t *testing.T) {
	for name, end := range map[string]func(sys *native.ActorSystem, pid actorsys.PID) error{
		"killed": func(sys *native.ActorSystem, pid actorsys.PID) error { return sys.Kill(pid) },
		"ended by its handler": func(sys *native.ActorSystem, pid actorsys.PID) error {
			_, err := sys.Call(t.Context(), pid, actorsys.Message{Name: "Quit", Args: nil})
			if errors.Is(err, actorsys.ErrNoProcess) {
				return nil
			}
			return err //nolint:wrapcheck // the test reads the error as it is
		},
	} {
		t.Run(name, func(t *testing.T) {
			sys := native.NewActorSystem()
			w := new(workshop)
			first, _, err := sys.SpawnNamed(t.Context(), w.spec(t), "meter/1")
			if err != nil {
				t.Fatal(err)
			}
			if err := end(sys, first); err != nil {
				t.Fatal(err)
			}
			assertFree(t, sys, "meter/1")
			second, _, err := sys.SpawnNamed(t.Context(), w.spec(t), "meter/1")
			if err != nil || second == first {
				t.Fatalf("SpawnNamed after the end = %v, %v; want a new actor, not %v", second, err, first)
			}
		})
	}
}

func TestActorSystem_SpawnNamed_emptyName(t *testing.T) {
	w := new(workshop)
	_, _, err := native.NewActorSystem().SpawnNamed(t.Context(), w.spec(t), "")
	const want = "native: spawn github.com/bilus/bennu/internal/native_test.meter as \"\": the name is empty"
	if err == nil || err.Error() != want {
		t.Fatalf("SpawnNamed = %v\nwant %s", err, want)
	}
	if got := w.built.Load(); got != 0 {
		t.Fatalf("the factory ran %d times; want none", got)
	}
}

var errRefused = errors.New("the registry refuses every name")

// refusing is a registry that gives out no name and remembers the process that asked.
type refusing struct {
	bus.Registry

	asked bus.PID
}

func (r *refusing) Register(_ context.Context, _ string, pid bus.PID) (bus.PID, error) {
	r.asked = pid
	return bus.PID{}, errRefused
}

func TestActorSystem_SpawnNamed_errorOfRegistry(t *testing.T) {
	names := &refusing{Registry: bus.LocalRegistry(), asked: bus.PID{}}
	sys, err := native.NewActorSystemWith(bus.Local(), names)
	if err != nil {
		t.Fatal(err)
	}
	w := new(workshop)
	_, _, err = sys.SpawnNamed(t.Context(), w.spec(t), "meter/1")
	const start = "native: spawn github.com/bilus/bennu/internal/native_test.meter as \"meter/1\": "
	if !errors.Is(err, errRefused) || !strings.HasPrefix(err.Error(), start) {
		t.Fatalf("SpawnNamed = %v\nwant the registry's error after %s", err, start)
	}
	if got := w.built.Load(); got != 0 {
		t.Fatalf("the factory ran %d times; want none", got)
	}
	soon, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if _, err := sys.Call(soon, names.asked, add(1)); !errors.Is(err, actorsys.ErrNoProcess) {
		t.Fatalf("a call to the refused actor's PID = %v; want ErrNoProcess", err)
	}
}

func TestActorSystem_SpawnNamed_sameNameForTwoSpecs(t *testing.T) {
	sys := native.NewActorSystem()
	measured, _, err := sys.SpawnNamed(t.Context(), new(workshop).spec(t), "1")
	if err != nil {
		t.Fatal(err)
	}
	kept, _, err := sys.SpawnNamed(t.Context(), keeperSpec(t, nil), "1")
	if err != nil || kept == measured {
		t.Fatalf("SpawnNamed of a keeper = %v, %v; want another actor than the meter %v", kept, err, measured)
	}
	if alive, err := sys.Call(t.Context(), kept, actorsys.Message{Name: "Alive", Args: nil}); alive != true || err != nil {
		t.Fatalf("Alive = %v, %v; want a keeper under the PID %v", alive, err, kept)
	}
	for spec, want := range map[string]actorsys.PID{actor.SpecName[meter](): measured, actor.SpecName[keeper](): kept} {
		if holder, held, err := sys.Whereis(t.Context(), spec, "1"); holder != want || !held || err != nil {
			t.Errorf("Whereis(%s, 1) = %v, %v, %v; want %v", spec, holder, held, err, want)
		}
	}
}

func TestActorSystem_Whereis_nameOfOtherSpec(t *testing.T) {
	sys := native.NewActorSystem()
	if _, _, err := sys.SpawnNamed(t.Context(), new(workshop).spec(t), "1"); err != nil {
		t.Fatal(err)
	}
	if holder, held, err := sys.Whereis(t.Context(), actor.SpecName[keeper](), "1"); !holder.IsZero() || held || err != nil {
		t.Fatalf("Whereis of a keeper = %v, %v, %v; want no holder, since a meter holds the name", holder, held, err)
	}
}

func TestActorSystem_Whereis_freeName(t *testing.T) {
	holder, held, err := native.NewActorSystem().Whereis(t.Context(), actor.SpecName[meter](), "meter/1")
	if !holder.IsZero() || held || err != nil {
		t.Fatalf("Whereis = %v, %v, %v; want no holder", holder, held, err)
	}
}

func TestActorSystem_SpawnNamed_callWaitsForStartOfHolder(t *testing.T) {
	sys := native.NewActorSystem()
	entered, release := make(chan struct{}), make(chan struct{})
	spec, err := actor.NewSpec[livectx.Ctx](func() (*meter, error) {
		close(entered)
		<-release
		return &meter{Actor: actor.Actor{}, ledger: new(ledger), sum: 0}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan actorsys.PID, 1)
	go func() {
		pid, _, err := sys.SpawnNamed(t.Context(), spec, "meter/1")
		if err != nil {
			t.Error(err)
		}
		started <- pid
	}()
	<-entered
	// The second caller gets the holder while the holder's factory still runs.
	holder, _, err := sys.SpawnNamed(t.Context(), new(workshop).spec(t), "meter/1")
	if err != nil {
		t.Fatal(err)
	}
	total := make(chan any, 1)
	go func() {
		got, err := sys.Call(t.Context(), holder, add(2))
		if err != nil {
			t.Error(err)
		}
		total <- got
	}()
	select {
	case got := <-total:
		t.Fatalf("the call returned %v before the holder's start ended", got)
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	if got := <-total; got != 2 {
		t.Fatalf("the call after the start = %v; want 2", got)
	}
	if first := <-started; first != holder {
		t.Fatalf("the first caller got %v, and the second %v; want one actor", first, holder)
	}
}
