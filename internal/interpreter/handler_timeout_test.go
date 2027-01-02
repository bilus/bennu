package interpreter_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
)

// slowPage runs script as its OnMount and as the handler of each actor message.
type slowPage struct {
	lifetimePage

	script func(lv livectx.Ctx) error
}

func (p *slowPage) New() (any, error) { return p, nil }

func (p *slowPage) OnMount(lv livectx.Ctx, _ livectx.Params) error {
	p.lv = lv
	return p.script(lv)
}

func (p *slowPage) HandleActorMessage(lv livectx.Ctx, state any, _ event.ActorMessage) (any, error) {
	return state, p.script(lv)
}

func returnsNil(livectx.Ctx) error { return nil }

func TestWithHandlerTimeout_endsProcess(t *testing.T) {
	returnsError := func(lv livectx.Ctx) error { <-lv.Done(); return lv.Err() }
	ignoresError := func(lv livectx.Ctx) error { <-lv.Done(); return nil }
	ignoresContext := func(livectx.Ctx) error { time.Sleep(time.Hour); return nil }
	for _, c := range []struct {
		name           string
		mount, handler func(livectx.Ctx) error
	}{
		{"handler returns the context's error", returnsNil, returnsError},
		{"handler returns no error", returnsNil, ignoresError},
		{"handler ignores the context", returnsNil, ignoresContext},
		{"mount", returnsError, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := new(slowPage)
				p.script = c.mount
				s := interpreter.New(p, interpreter.WithHandlerTimeout(time.Second))
				effects, ended := s.Handle(event.Join{View: "/slow", Route: "/slow", URL: "", Session: nil})
				if c.handler != nil {
					p.script = c.handler
					effects, ended = s.Handle(event.NewActorMessage(actorsys.Message{Name: "Tick", Args: nil}))
				}
				if !ended || !crashed(effects) {
					t.Fatalf("the late handler gave %v, ended %v; want the crash that makes the browser join again", effects, ended)
				}
			})
		})
	}
}

func TestWithHandlerTimeout_countsEachHandlerAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := new(slowPage)
		p.script = returnsNil
		s := interpreter.New(p, interpreter.WithHandlerTimeout(time.Second))
		s.Handle(event.Join{View: "/slow", Route: "/slow", URL: "", Session: nil})
		p.script = func(livectx.Ctx) error { time.Sleep(900 * time.Millisecond); return nil }
		for n := range 3 {
			if effects, ended := s.Handle(event.NewActorMessage(actorsys.Message{Name: "Tick", Args: nil})); ended {
				t.Fatalf("handler %d within the limit ended the process: %v", n+1, effects)
			}
		}
		time.Sleep(time.Hour)
		if err := context.Cause(p.lv); err != nil {
			t.Fatalf("the context of the idle process ended: %v", err)
		}
	})
}
