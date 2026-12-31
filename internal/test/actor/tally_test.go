package actor_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bilus/bennu"
	testactor "github.com/bilus/bennu/internal/test/actor"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

type fixture struct {
	lv   bennu.Ctx
	gate chan struct{}
}

func startApp(t *testing.T) fixture {
	t.Helper()
	app, err := bennu.NewApp()
	if err != nil {
		t.Fatal(err)
	}
	return fixture{lv: app.Ctx(t.Context()), gate: make(chan struct{})}
}

func (f fixture) spawnTally(t *testing.T, name string) testactor.TallyRef {
	t.Helper()
	ref, err := bennu.Spawn(f.lv, func() (*testactor.Tally, error) { return testactor.NewTally(name, f.gate), nil })
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

func TestTallyRef_Add_returnsResult(t *testing.T) {
	f := startApp(t)
	a, b := f.spawnTally(t, "a"), f.spawnTally(t, "b")
	if _, err := a.Add(f.lv, 2); err != nil {
		t.Fatal(err)
	}
	total, err := a.Add(f.lv, 3)
	if err != nil || total != 5 {
		t.Fatalf("a.Add = %d, %v; want 5", total, err)
	}
	if total, err = b.Add(f.lv, 1); err != nil || total != 1 {
		t.Fatalf("b.Add = %d, %v; want 1", total, err)
	}
}

func TestTallyRef_Reset_returnsAfterHandler(t *testing.T) {
	f := startApp(t)
	ref := f.spawnTally(t, "a")
	if _, err := ref.Add(f.lv, 4); err != nil {
		t.Fatal(err)
	}
	if err := ref.Reset(f.lv); err != nil {
		t.Fatal(err)
	}
	if total, err := ref.Total(f.lv); err != nil || total != 0 {
		t.Fatalf("Total after Reset = %d, %v; want 0", total, err)
	}
	if err := ref.CastPause(f.lv); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := ref.Reset(f.lv.WithContext(ctx)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Reset behind Pause = %v; want the deadline, since Reset waits for its handler", err)
	}
	close(f.gate)
}

func TestTallyRef_CastReset_returnsBeforeHandler(t *testing.T) {
	f := startApp(t)
	ref := f.spawnTally(t, "a")
	if _, err := ref.Add(f.lv, 4); err != nil {
		t.Fatal(err)
	}
	if err := ref.CastPause(f.lv); err != nil { // returns while the tally waits at the gate
		t.Fatal(err)
	}
	if err := ref.CastReset(f.lv); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := ref.Total(f.lv.WithContext(ctx)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Total behind Pause = %v; want the deadline", err)
	}
	close(f.gate)
	if total, err := ref.Total(f.lv); err != nil || total != 0 {
		t.Fatalf("Total after Reset = %d, %v; want 0", total, err)
	}
}

func TestTallyRef_Total_errNoProcess(t *testing.T) {
	f := startApp(t)
	ref := testactor.TallyRef{PID: bennu.PID{Node: "elsewhere", ID: 99}, Name: ""}
	if _, err := ref.Total(f.lv); !errors.Is(err, bennu.ErrNoProcess) {
		t.Fatalf("Total = %v; want ErrNoProcess", err)
	}
	if err := ref.Reset(f.lv); !errors.Is(err, bennu.ErrNoProcess) {
		t.Fatalf("Reset = %v; want ErrNoProcess", err)
	}
}

func TestKill_endsActor(t *testing.T) {
	f := startApp(t)
	ref := f.spawnTally(t, "a")
	if err := bennu.Kill(f.lv, ref.PID); err != nil {
		t.Fatal(err)
	}
	test.AssertEventually(t, func() bool {
		_, err := ref.Total(f.lv)
		return errors.Is(err, bennu.ErrNoProcess)
	}, "ErrNoProcess from the killed tally")
	if err := bennu.Kill(f.lv, ref.PID); !errors.Is(err, bennu.ErrNoProcess) {
		t.Fatalf("Kill of the ended tally = %v; want ErrNoProcess", err)
	}
}

func TestSpawnNamed_returnsHolderOfName(t *testing.T) {
	f := startApp(t)
	built := 0
	hire := func() (*testactor.Tally, error) {
		built++
		return testactor.NewTally("a", f.gate), nil
	}
	first, started, err := bennu.SpawnNamed(f.lv, hire, "a")
	if err != nil || !started {
		t.Fatalf("the first SpawnNamed = %v, %v, %v; want a started tally", first, started, err)
	}
	second, started, err := bennu.SpawnNamed(f.lv, hire, "a")
	if err != nil || second != first || started || built != 1 {
		t.Fatalf("the second SpawnNamed = %v, %v, %v after %d runs of the factory; want %v, no start and 1 run", second, started, err, built, first)
	}
	if _, err := first.Add(f.lv, 2); err != nil {
		t.Fatal(err)
	}
	if got, err := second.Total(f.lv); got != 2 || err != nil {
		t.Fatalf("Total through the second Ref = %v, %v; want 2", got, err)
	}
	found, held, err := bennu.Whereis[testactor.TallyRef](f.lv, "a")
	if found != first || !held || err != nil {
		t.Fatalf("Whereis = %v, %v, %v; want %v", found, held, err, first)
	}
	if got, err := found.Total(f.lv); got != 2 || err != nil {
		t.Fatalf("Total through the Ref of Whereis = %v, %v; want 2", got, err)
	}
	if holder, held, err := bennu.Whereis[testactor.TallyRef](f.lv, "b"); !holder.PID.IsZero() || held || err != nil {
		t.Fatalf("Whereis of a free name = %v, %v, %v; want no holder", holder, held, err)
	}
	if holder, held, err := bennu.Whereis[testactor.AuditorRef](f.lv, "a"); !holder.PID.IsZero() || held || err != nil {
		t.Fatalf("Whereis of an auditor = %v, %v, %v; want no holder, since a tally holds the name", holder, held, err)
	}
}

func TestSpawnNamed_refReachesNextHolder(t *testing.T) {
	f := startApp(t)
	hire := func() (*testactor.Tally, error) { return testactor.NewTally("a", f.gate), nil }
	ref, _, err := bennu.SpawnNamed(f.lv, hire, "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := bennu.Kill(f.lv, ref.PID); err != nil {
		t.Fatal(err)
	}
	test.AssertEventually(t, func() bool {
		_, held, err := bennu.Whereis[testactor.TallyRef](f.lv, "a")
		return err == nil && !held
	}, "the free name of the killed tally")
	if _, err := ref.Total(f.lv); !errors.Is(err, bennu.ErrNoProcess) {
		t.Fatalf("Total without a holder of the name = %v; want ErrNoProcess", err)
	}
	next, started, err := bennu.SpawnNamed(f.lv, hire, "a")
	if err != nil || !started || next.PID == ref.PID {
		t.Fatalf("SpawnNamed after the kill = %v, %v, %v; want another process than %v", next, started, err, ref.PID)
	}
	if _, err := ref.Add(f.lv, 2); err != nil {
		t.Fatalf("Add through the Ref of the killed tally = %v; want the next holder of the name", err)
	}
	byHand := testactor.TallyRef{PID: bennu.PID{}, Name: "a"}
	if total, err := byHand.Total(f.lv); total != 2 || err != nil {
		t.Fatalf("Total through a Ref with the name alone = %d, %v; want 2", total, err)
	}
	if _, err := (testactor.TallyRef{PID: ref.PID, Name: ""}).Total(f.lv); !errors.Is(err, bennu.ErrNoProcess) {
		t.Fatalf("Total through the killed tally's PID alone = %v; want ErrNoProcess", err)
	}
}

// taken is a registry in which another node's process holds every name.
type taken struct{ bennu.Registry }

func (taken) Register(context.Context, string, bennu.PID) (bennu.PID, error) {
	return bennu.PID{Node: "far", ID: 7}, nil
}

func TestWithRegistry_keepsNamesOfSpawnNamed(t *testing.T) {
	app, err := bennu.NewApp(bennu.WithRegistry(taken{Registry: bus.LocalRegistry()}))
	if err != nil {
		t.Fatal(err)
	}
	built := 0
	ref, started, err := bennu.SpawnNamed(app.Ctx(t.Context()), func() (*testactor.Tally, error) {
		built++
		return testactor.NewTally("a", nil), nil
	}, "a")
	if want := (bennu.PID{Node: "far", ID: 7}); ref.PID != want || started || err != nil || built != 0 {
		t.Fatalf("SpawnNamed = %v, %v, %v after %d runs of the factory; want the registry's holder %v and no run", ref, started, err, built, want)
	}
}
