package interpreter_test

import (
	"testing"

	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/interpreter"
)

func TestInterpreter_Handle_joinWithAnotherRoute(t *testing.T) {
	s := interpreter.New(new(lifetimePage))
	effects, dead := s.Handle(event.Join{View: "/teams/{name}", Route: "/teams/new", URL: "/teams/new", Session: nil})
	if !dead || !crashed(effects) {
		t.Errorf("the join got %+v; want a crash", effects)
	}
}
