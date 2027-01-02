// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package interpreter_test

import (
	"errors"
	"net/url"
	"slices"
	"testing"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/tree"
)

// lifetimePage records the Ctx its OnMount received, and its handler fails.
type lifetimePage struct{ lv livectx.Ctx }

func (p *lifetimePage) New() (any, error) { return p, nil }

func (p *lifetimePage) OnMount(lv livectx.Ctx, _ livectx.Params) error {
	p.lv = lv
	return nil
}

func (p *lifetimePage) Render(livectx.Ctx, any) (*tree.Tree, error) {
	return tree.New([]string{"<p>x</p>"}), nil
}

func (p *lifetimePage) HandleClientEvent(_ livectx.Ctx, state any, _ event.ClientEvent) (any, error) {
	return state, errors.New("scripted failure")
}

func (p *lifetimePage) HandleActorMessage(_ livectx.Ctx, state any, _ event.ActorMessage) (any, error) {
	return state, nil
}

// crashed reports whether effects is the one Crash a dead process replies with.
func crashed(effects []effect.Effect) bool {
	if len(effects) != 1 {
		return false
	}
	_, ok := effects[0].(effect.Crash)
	return ok
}

// TestInterpreter_Cancel_endsCtx checks Cancel ends the Ctx the mount received, and
// that the interpreter ignores what comes after.
func TestInterpreter_Cancel_endsCtx(t *testing.T) {
	p := &lifetimePage{}
	s := interpreter.New(p)
	if _, dead := s.Handle(event.Join{}); dead {
		t.Fatal("the join crashed")
	}
	if p.lv.Err() != nil {
		t.Fatal("the Ctx ended before Cancel")
	}
	s.Cancel()
	if p.lv.Err() == nil {
		t.Fatal("Cancel left the Ctx running")
	}
	if _, dead := s.Handle(event.ClientEvent{}); !dead {
		t.Fatal("a canceled interpreter handled a message")
	}
}

// TestCrashCancelsTheCtx checks a crash ends the Ctx too.
func TestCrashCancelsTheCtx(t *testing.T) {
	p := &lifetimePage{}
	s := interpreter.New(p)
	s.Handle(event.Join{})
	effects, dead := s.Handle(event.ClientEvent{})
	if !dead || !crashed(effects) {
		t.Fatalf("a failing handler replied %+v, dead=%v; want a crash and dead", effects, dead)
	}
	if p.lv.Err() == nil {
		t.Fatal("the crash left the Ctx running")
	}
}

// badge is a state with an Actor, whose OnInit records the process it is bound to.
type badge struct {
	actor.Actor

	seen []actorsys.PID
}

// badgeView creates a badge that shares its record with the test.
type badgeView struct {
	lifetimePage

	seen *[]actorsys.PID
}

func (v *badgeView) New() (any, error) {
	return &badge{Actor: actor.Actor{}, seen: nil}, nil
}

func (b *badge) OnInit(livectx.Ctx) error {
	b.seen = append(b.seen, b.PID())
	return nil
}

func (v *badgeView) Render(_ livectx.Ctx, state any) (*tree.Tree, error) {
	*v.seen = append(*v.seen, state.(*badge).seen...)
	return tree.New([]string{"<p>x</p>"}), nil
}

func TestInterpreter_Handle_actorBoundAtJoinAlone(t *testing.T) {
	var seen []actorsys.PID
	joined := actorsys.PID{Node: "n", ID: 7}
	v := &badgeView{lifetimePage: lifetimePage{}, seen: &seen}
	u, _ := url.Parse("http://bennu.test/")
	if _, report := interpreter.DeadRender(v, livectx.New(t.Context(), false), livectx.NewParams("/", u, nil)); report != nil {
		t.Fatalf("the dead render failed: %+v", report)
	}
	if _, dead := interpreter.New(v).Handle(event.Join{Self: joined}); dead {
		t.Fatal("the join crashed")
	}
	if want := []actorsys.PID{{}, joined}; !slices.Equal(seen, want) {
		t.Fatalf("OnInit saw the processes %v; want %v, none in the dead render and the join's own", seen, want)
	}
}
