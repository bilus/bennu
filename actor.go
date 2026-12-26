package bennu //nolint:revive // app.go holds the package comment

import (
	"context"
	"fmt"

	"github.com/bilus/bennu/internal/actor"
)

// Actor marks a struct as an actor: embed it, and each exported method that
// takes a Ctx first becomes a handler. The handlers of one actor run one at a
// time, so they need no lock for the actor's own fields.
//
// A handler or a factory that calls its own actor waits forever, and so does
// one that sends its own actor more calls than the inbox of 64 holds.
//
// Arguments and replies are not copied. Pass values, or treat a slice, a map
// or a pointer as read-only once it has crossed to another actor or page.
type Actor = actor.Actor

// Topic marks an interface as a topic: embed it, and a call of one of its
// methods reaches every page that subscribed its state.
type Topic = actor.Topic

// RegisterActor makes the actors that factory creates available to calls.
// An actor starts at the first call for its key, with factory's result as its state.
// It panics for a type that is registered already, and for a handler with an unsupported signature.
func RegisterActor[T any](app *App, factory func(lv Ctx, key string) (*T, error)) {
	spec, err := actor.NewSpec(factory)
	if err == nil {
		err = app.engine.RegisterActor(spec)
	}
	if err != nil {
		panic(fmt.Sprintf("bennu: %v", err))
	}
}

// Ctx returns a context outside any page, for calls to actors from other code.
func (a App) Ctx(ctx context.Context) Ctx { return a.engine.Ctx(ctx) }
