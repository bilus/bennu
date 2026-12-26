package interpreter_test

import (
	"slices"
	"testing"

	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
)

func TestAJoinPassesItsContextThroughEachHookInOrder(t *testing.T) {
	var ran []string
	hook := func(name string) interpreter.Option {
		return interpreter.WithCtxHook(func(lv livectx.Ctx) livectx.Ctx {
			ran = append(ran, name)
			return lv
		})
	}
	s := interpreter.New(new(lifetimePage), hook("first"), hook("second"))
	if _, dead := s.Handle(event.Join{View: "", URL: "/", ClientURL: "/", Session: nil}); dead {
		t.Fatal("the join was rejected")
	}
	if want := []string{"first", "second"}; !slices.Equal(ran, want) {
		t.Fatalf("the hooks ran as %v; want %v", ran, want)
	}
}
