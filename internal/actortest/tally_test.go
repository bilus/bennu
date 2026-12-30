package actortest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/actortest"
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

func (f fixture) spawnTally(t *testing.T, name string) actortest.TallyRef {
	t.Helper()
	pid, err := bennu.Spawn(f.lv, func() (*actortest.Tally, error) { return actortest.NewTally(name, f.gate), nil })
	if err != nil {
		t.Fatal(err)
	}
	return actortest.TallyRef{PID: pid}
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
	ref := actortest.TallyRef{PID: bennu.PID{Node: "elsewhere", ID: 99}}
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
