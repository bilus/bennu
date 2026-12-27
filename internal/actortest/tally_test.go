package actortest_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/actortest"
)

type fixture struct {
	app    *bennu.App
	lv     bennu.Ctx
	starts *atomic.Int32
	gate   chan struct{}
}

func startAppWithTallyActor(t *testing.T) fixture {
	t.Helper()
	starts, gate := new(atomic.Int32), make(chan struct{})
	app := bennu.NewApp()
	bennu.RegisterActor(&app, actortest.NewTallyFactory(starts, gate))
	return fixture{app: &app, lv: app.Ctx(t.Context()), starts: starts, gate: gate}
}

func TestARefCallReturnsTheHandlersResult(t *testing.T) {
	f := startAppWithTallyActor(t)
	a, b := actortest.TallyRef{Key: "a"}, actortest.TallyRef{Key: "b"}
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

func TestARefCallWithoutAResultIsQueued(t *testing.T) {
	f := startAppWithTallyActor(t)
	ref := actortest.TallyRef{Key: "a"}
	if _, err := ref.Add(f.lv, 4); err != nil {
		t.Fatal(err)
	}
	if err := ref.Pause(f.lv); err != nil { // returns while the tally waits at the gate
		t.Fatal(err)
	}
	if err := ref.Reset(f.lv); err != nil {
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

func TestAnActorStartsByItsFactory(t *testing.T) {
	f := startAppWithTallyActor(t)
	ref := actortest.TallyRef{Key: "a"}
	for range 2 {
		if _, err := ref.Total(f.lv); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.starts.Load(); n != 1 {
		t.Fatalf("the factory ran %d times for one key; want 1", n)
	}
}

func TestAFailedFactoryReachesTheCallerAndTheNextCallStartsAgain(t *testing.T) {
	f := startAppWithTallyActor(t)
	ref := actortest.TallyRef{Key: "broken"}
	for range 2 {
		if _, err := ref.Total(f.lv); !errors.Is(err, actortest.ErrBroken) {
			t.Fatalf("Total = %v; want ErrBroken", err)
		}
	}
	if n := f.starts.Load(); n != 2 {
		t.Fatalf("the factory ran %d times; want 2", n)
	}
}
