package interpreter_test

import (
	"testing"
	"time"

	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
)

var firstJoin = event.Join{View: "p", URL: "", ClientURL: "", Session: nil}

// unmountPage counts the calls of its OnUnmount and keeps what the last one saw of its Ctx.
type unmountPage struct {
	lifetimePage

	calls     int
	err       error
	remaining time.Duration
}

func (p *unmountPage) New() (any, error) { return p, nil }

func (p *unmountPage) OnUnmount(lv livectx.Ctx) {
	p.calls++
	p.err = lv.Err()
	if deadline, ok := lv.Deadline(); ok {
		p.remaining = time.Until(deadline)
	}
}

func TestInterpreter_Close_runsOnUnmountOnce(t *testing.T) {
	p := new(unmountPage)
	s := interpreter.New(p)
	if _, dead := s.Handle(firstJoin); dead {
		t.Fatal("the join crashed")
	}
	s.Close()
	s.Close()
	if p.calls != 1 {
		t.Fatalf("two calls of Close ran OnUnmount %d times; want 1", p.calls)
	}
	if _, dead := s.Handle(event.NewFailure("test", nil)); !dead {
		t.Fatal("the interpreter handled a message after Close")
	}
}

func TestInterpreter_Close_limitsNewCtx(t *testing.T) {
	p := new(unmountPage)
	s := interpreter.New(p)
	s.Handle(firstJoin)
	s.Cancel()
	s.Close()
	if p.err != nil || p.remaining <= 0 || p.remaining > 5*time.Second {
		t.Fatalf("OnUnmount got a Ctx with the error %v and %v left; want none and 5s at most", p.err, p.remaining)
	}
}

func TestInterpreter_Close_noopBeforeJoin(t *testing.T) {
	p := new(unmountPage)
	interpreter.New(p).Close()
	if p.calls != 0 {
		t.Fatal("OnUnmount ran for a view that never started")
	}
}
