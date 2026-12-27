package bennu //nolint:revive // app.go holds the package comment

import (
	"context"
	"fmt"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
)

// Actor marks the struct that embeds it as an actor.
//
// A handler or a factory that calls its own actor waits forever.
//
// Arguments and replies are not copied: treat a slice, a map or a pointer as
// read-only once it has crossed to another actor or view.
type Actor = actor.Actor

// PID identifies one running actor or view.
type PID = actorsys.PID

// Topic marks the interface that embeds it as a topic.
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

// Spawn starts an actor with factory's result as its state and returns after its Init.
//
// It returns the error of the factory or of Init. An Init that calls the
// actor that spawns it waits forever.
func Spawn[T actor.HasActor](lv Ctx, factory func() (*T, error)) (PID, error) {
	return actor.Spawn(lv, factory) //nolint:wrapcheck // the actor system names the spawn
}

// Ctx returns a context outside any view, for calls to actors from other code.
func (a App) Ctx(ctx context.Context) Ctx { return a.engine.Ctx(ctx) }
