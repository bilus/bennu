package interpreter_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
)

// closingPage closes its own interpreter in its OnMount, as a rejoin
// does, and then fails it with err.
type closingPage struct {
	lifetimePage
	s   *interpreter.Interpreter
	err func(lv livectx.Ctx) error
}

func (p *closingPage) New() (any, error) { return p, nil }

func (p *closingPage) OnMount(lv livectx.Ctx, _ livectx.Params) error {
	p.s.Cancel()
	return p.err(lv)
}

func TestInterpreter_Cancel(t *testing.T) {
	for _, c := range []struct {
		name  string
		err   func(lv livectx.Ctx) error
		crash bool
	}{
		{"the canceled context's error ends the process quietly", func(lv livectx.Ctx) error {
			return fmt.Errorf("load: %w", lv.Err())
		}, false},
		{"an unrelated error still crashes the process", func(livectx.Ctx) error {
			return errors.New("storage failed")
		}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := new(closingPage)
			p.err = c.err
			p.s = interpreter.New(p)
			var join event.Join
			effects, dead := p.s.Handle(join)
			if !dead {
				t.Fatal("the process outlived Cancel")
			}
			if got := crashed(effects); got != c.crash {
				t.Errorf("the join's effects are %v, want a crash: %v", effects, c.crash)
			}
		})
	}
}
