package bennu //nolint:revive // app.go holds the package comment

import (
	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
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

// ErrNoProcess is the error of a call or cast to a PID that no process runs under.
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

// Kill ends the actor after the handler that runs at that moment; its queued messages do not run.
//
// A caller that waits for the actor gets ErrNoProcess. Kill returns
// ErrNoProcess for a PID without a process, and an error for a view's PID.
func Kill(lv Ctx, pid PID) error {
	return livectx.Kill(lv, pid) //nolint:wrapcheck // the actor system names the kill
}
