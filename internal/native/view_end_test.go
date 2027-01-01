package native_test

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/test"
)

// crash calls the handler that crashes the board and returns the call's error.
func crash(t *testing.T, sys *native.ActorSystem, b *board) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := sys.Call(ctx, b.PID(), actorsys.Message{Name: "Crash", Args: nil})
	return err //nolint:wrapcheck // the tests compare the system's own error
}

func TestActorSystem_Call_errNoProcessWhenViewCrashesWithBusyDebugSubscriber(t *testing.T) {
	a := newArena(t)
	subscriber, child := newBoard(), newBoard()
	subscriber.hold = make(chan struct{})
	defer close(subscriber.hold)
	a.open(t, "lv:subscriber", subscriber)
	withActors := interpreter.WithCtxHook(func(lv livectx.Ctx) livectx.Ctx { return livectx.WithActors(lv, a.sys) })
	a.conn.Spawn(interpreter.New(child, withActors), joinOf("lv:child", "", "", event.Join{View: "p", URL: "", ClientURL: "", Session: nil}), "lv:subscriber")
	test.AssertEventually(t, func() bool { return len(a.in.got()) == 2 }, "the child's join")
	a.conn.Deliver(eventOf("lv:subscriber"))
	<-subscriber.entered // the subscriber reads no further message

	if err := crash(t, a.sys, child); !errors.Is(err, actorsys.ErrNoProcess) {
		t.Fatalf("the call to the crashed view returned %v; want ErrNoProcess", err)
	}
}

func TestActorSystem_Call_timeoutWhenViewBusy(t *testing.T) {
	a := newArena(t)
	busy := newBoard()
	busy.hold = make(chan struct{})
	defer close(busy.hold)
	a.open(t, "lv:busy", busy)
	a.conn.Deliver(eventOf("lv:busy"))
	<-busy.entered // the view reads no further message

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := a.sys.Call(ctx, busy.PID(), actorsys.Message{Name: "Added", Args: []any{0}}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a call to the busy view returned %v; want the deadline's error", err)
	}
}

func TestConn_Spawn_noopAfterClose(t *testing.T) {
	a := newArena(t)
	a.conn.Close()
	late := &page{} //nolint:exhaustruct_v5 // a page without a script
	a.conn.Spawn(interpreter.New(late), joinOf("lv:late", "", "", event.Join{View: "p", URL: "", ClientURL: "", Session: nil}))
	if next := a.sys.RegisterView(new(listener)); next.ID != 1 {
		t.Fatalf("the next view got the PID %v; want the ID 1, since the closed connection started none", next)
	}
	if late.joins() != 0 {
		t.Fatal("the closed connection mounted a view")
	}
}

func TestActorSystem_Call_errNoProcessWhenViewCrashesWithFullOutbox(t *testing.T) {
	sys := native.NewActorSystem()
	conn := native.NewConn(sys, keepReply) // nobody reads its replies
	t.Cleanup(func() {
		go func() {
			for range conn.Replies() { //nolint:revive // drains the outbox so that Close returns
			}
		}()
		conn.Close()
	})
	withActors := interpreter.WithCtxHook(func(lv livectx.Ctx) livectx.Ctx { return livectx.WithActors(lv, sys) })
	b := newBoard()
	conn.Spawn(interpreter.New(b, withActors), joinOf("lv:1", "", "", event.Join{View: "p", URL: "", ClientURL: "", Session: nil}))
	<-conn.Replies() // the join's reply: the board holds its PID from here on
	for n := range 64 {
		conn.Spawn(interpreter.New(newBoard(), withActors), joinOf("lv:fill"+strconv.Itoa(n), "", "", event.Join{View: "p", URL: "", ClientURL: "", Session: nil}))
	}
	test.AssertEventually(t, func() bool { return len(conn.Replies()) == 64 }, "a full outbox")

	if err := crash(t, sys, b); !errors.Is(err, actorsys.ErrNoProcess) {
		t.Fatalf("the call to the crashed view returned %v; want ErrNoProcess", err)
	}
	if err := sys.Cast(context.Background(), b.PID(), actorsys.Message{Name: "Added", Args: []any{1}}); !errors.Is(err, actorsys.ErrNoProcess) {
		t.Fatalf("a cast to the crashed view = %v; want ErrNoProcess", err)
	}
}
