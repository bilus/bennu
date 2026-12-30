package native_test

import (
	"context"
	"errors"
	"strings"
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

// sentry is the actor of the kill tests: Hold waits inside its handler, Mark and Tap count.
type sentry struct {
	actor.Actor

	entered chan struct{} // Hold reports here that it runs
	release chan struct{} // Hold returns once this closes
	held    atomic.Int64
	marked  atomic.Int64
}

func (s *sentry) Hold(livectx.Ctx) {
	s.entered <- struct{}{}
	<-s.release
	s.held.Add(1)
}

func (s *sentry) Mark(livectx.Ctx) (int64, error) { return s.marked.Add(1), nil }

func (s *sentry) Tap(livectx.Ctx) { s.marked.Add(1) }

// Watch waits for the end of its context and tells whether a kill ended it.
func (s *sentry) Watch(lv livectx.Ctx) (bool, error) {
	s.entered <- struct{}{}
	<-lv.Done()
	return errors.Is(context.Cause(lv), actorsys.ErrNoProcess), nil
}

// Leave kills its own actor and returns the error of the kill.
func (s *sentry) Leave(lv livectx.Ctx) error {
	return livectx.Kill(lv, s.PID()) //nolint:wrapcheck // the test reads the error as it is
}

// posted spawns a sentry and returns it with its PID.
func posted(t *testing.T, sys *native.ActorSystem) (*sentry, actorsys.PID) {
	t.Helper()
	s := &sentry{Actor: actor.Actor{}, entered: make(chan struct{}, 1), release: make(chan struct{}), held: atomic.Int64{}, marked: atomic.Int64{}}
	return s, spawned(t, sys, func() (*sentry, error) { return s, nil })
}

// assertGone waits until a call finds no process under the PID.
func assertGone(t *testing.T, sys *native.ActorSystem, pid actorsys.PID) {
	t.Helper()
	test.AssertEventually(t, func() bool {
		_, err := sys.Call(t.Context(), pid, actorsys.Message{Name: "Mark", Args: nil})
		return errors.Is(err, actorsys.ErrNoProcess)
	}, "no process under %v", pid)
}

func TestActorSystem_Kill_endsActorAfterRunningHandler(t *testing.T) {
	sys := native.NewActorSystem()
	s, pid := posted(t, sys)
	if err := sys.Cast(t.Context(), pid, actorsys.Message{Name: "Hold", Args: nil}); err != nil {
		t.Fatal(err)
	}
	<-s.entered
	// The taps wait in the mailbox when the kill arrives.
	for range 8 {
		if err := sys.Cast(t.Context(), pid, actorsys.Message{Name: "Tap", Args: nil}); err != nil {
			t.Fatal(err)
		}
	}
	waiting := make(chan error, 1)
	go func() {
		_, err := sys.Call(t.Context(), pid, actorsys.Message{Name: "Mark", Args: nil})
		waiting <- err
	}()
	if err := sys.Kill(pid); err != nil {
		t.Fatal(err)
	}
	if err := sys.Kill(pid); err != nil {
		t.Fatalf("a second Kill = %v; want no error while the actor still runs its handler", err)
	}
	close(s.release)
	if err := <-waiting; !errors.Is(err, actorsys.ErrNoProcess) {
		t.Fatalf("the waiting call = %v; want ErrNoProcess", err)
	}
	assertGone(t, sys, pid)
	if s.held.Load() != 1 || s.marked.Load() != 0 {
		t.Fatalf("Hold finished %d times, and Tap and Mark ran %d times; want 1 and 0", s.held.Load(), s.marked.Load())
	}
}

func TestActorSystem_Kill_cancelsContextOfRunningHandler(t *testing.T) {
	sys := native.NewActorSystem()
	s, pid := posted(t, sys)
	soon, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	type reply struct {
		killed any
		err    error
	}
	watched := make(chan reply, 1)
	go func() {
		killed, err := sys.Call(soon, pid, actorsys.Message{Name: "Watch", Args: nil})
		watched <- reply{killed: killed, err: err}
	}()
	<-s.entered
	if err := sys.Kill(pid); err != nil {
		t.Fatal(err)
	}
	if got := <-watched; got.killed != true || got.err != nil {
		t.Fatalf("Watch = %v, %v; want a context that the kill ended, with ErrNoProcess as its cause", got.killed, got.err)
	}
	assertGone(t, sys, pid)
}

func TestActorSystem_Kill_byActorItself(t *testing.T) {
	sys := native.NewActorSystem()
	s, pid := posted(t, sys)
	if _, err := sys.Call(t.Context(), pid, actorsys.Message{Name: "Leave", Args: nil}); err != nil {
		t.Fatalf("Leave = %v; want the handler's result before the actor ends", err)
	}
	assertGone(t, sys, pid)
	if s.marked.Load() != 0 {
		t.Fatalf("Mark ran %d times after the actor killed itself; want 0", s.marked.Load())
	}
}

func TestActorSystem_Kill_endsSubscriptions(t *testing.T) {
	sys := native.NewActorSystem()
	counts := new(ledger)
	hired := func() (*meter, error) { return &meter{Actor: actor.Actor{}, ledger: counts, sum: 0}, nil }
	killed, kept := spawned(t, sys, hired), spawned(t, sys, hired)
	if err := sys.Kill(killed); err != nil {
		t.Fatal(err)
	}
	assertGone(t, sys, killed)
	if err := sys.Broadcast(ticks, actorsys.Message{Name: "Tick", Args: nil}); err != nil {
		t.Fatal(err)
	}
	// A call runs behind the tick in the mailbox of the meter that stayed.
	if _, err := sys.Call(t.Context(), kept, actorsys.Message{Name: "Add", Args: []any{1}}); err != nil {
		t.Fatal(err)
	}
	if got := counts.ticked.Load(); got != 1 {
		t.Fatalf("%d meters took the tick; want the one that was not killed", got)
	}
}

func TestActorSystem_Kill_errors(t *testing.T) {
	sys := native.NewActorSystemWithNode("n", bus.Local())
	view := sys.RegisterView(new(listener))
	for name, c := range map[string]struct {
		pid  actorsys.PID
		want string
	}{
		"no process":   {pid: actorsys.PID{Node: "n", ID: 99}, want: "native: kill <n.99>: no process"},
		"a view":       {pid: view, want: "the kill of a view is not supported"},
		"another node": {pid: actorsys.PID{Node: "m", ID: 1}, want: "native: kill <m.1>: the kill of a process of another node is not supported"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := sys.Kill(c.pid); err == nil || !strings.HasSuffix(err.Error(), c.want) {
				t.Fatalf("Kill = %v; want an error that ends with %q", err, c.want)
			}
		})
	}
	if err := sys.Kill(actorsys.PID{Node: "n", ID: 99}); !errors.Is(err, actorsys.ErrNoProcess) {
		t.Fatalf("Kill = %v; want ErrNoProcess", err)
	}
}
