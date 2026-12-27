package bennu //nolint:revive // app.go holds the package comment

import (
	"context"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
)

// Actor marks the struct that embeds it as an actor.
//
// A handler or an Init that calls its own actor waits forever.
//
// Arguments and replies are not copied: treat a slice, a map or a pointer as
// read-only once it has crossed to another actor or view.
type Actor = actor.Actor

// PID identifies one running actor or view.
type PID = actorsys.PID

// ErrNoProcess is the error of a call or send to a PID that no process runs under.
var ErrNoProcess = actorsys.ErrNoProcess

// Topic marks the interface that embeds it as a topic.
type Topic = actor.Topic

// Spawn starts an actor with factory's result as its state and returns after its Init.
//
// It returns the error of the factory or of Init. An Init that calls the
// actor that spawns it waits forever.
func Spawn[T actor.HasActor](lv Ctx, factory func() (*T, error)) (PID, error) {
	return actor.Spawn(lv, factory) //nolint:wrapcheck // the actor system names the spawn
}

// Ctx returns a context outside any view, for calls to actors from other code.
func (a App) Ctx(ctx context.Context) Ctx { return a.engine.Ctx(ctx) }
