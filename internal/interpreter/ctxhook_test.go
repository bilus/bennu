package interpreter_test

import (
	"context"
	"slices"
	"testing"

	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
)

// hooksRan is the context key of the names that the hooks of this test leave.
type hooksRan struct{}

func TestAJoinPassesItsContextThroughEachHookInOrder(t *testing.T) {
	hook := func(name string) interpreter.Option {
		return interpreter.WithCtxHook(func(lv livectx.Ctx) livectx.Ctx {
			ran, _ := lv.Value(hooksRan{}).([]string)
			return lv.WithContext(context.WithValue(lv.Context, hooksRan{}, append(slices.Clone(ran), name)))
		})
	}
	page := new(lifetimePage)
	s := interpreter.New(page, hook("first"), hook("second"))
	if _, dead := s.Handle(event.Join{View: "", URL: "/", ClientURL: "/", Session: nil}); dead {
		t.Fatal("the join was rejected")
	}
	ran, _ := page.lv.Value(hooksRan{}).([]string)
	if want := []string{"first", "second"}; !slices.Equal(ran, want) {
		t.Fatalf("the mount's context holds the hooks %v; want %v", ran, want)
	}
}
