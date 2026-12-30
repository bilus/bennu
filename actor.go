package bennu //nolint:revive // app.go holds the package comment

import (
	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/pkg/bus"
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

// ActorNameConflict tells an actor that another process took its name.
type ActorNameConflict = bus.NameConflict

// ErrNoProcess is the error of a call or cast to a PID that no process runs under.
var ErrNoProcess = actorsys.ErrNoProcess

// Topic marks the interface that embeds it as a topic.
type Topic = actor.Topic

// Spawn starts an actor with factory's result as its state and returns after its Init.
//
// It returns the error of the factory or of Init. An Init that calls the
// actor that spawns it waits forever.
func Spawn[T actor.HasActor, P actor.CallbackWitness[T]](lv Ctx, factory func() (*T, error)) (PID, error) {
	return actor.Spawn[T, P](lv, factory) //nolint:wrapcheck // the actor system names the spawn
}

// SpawnNamed starts an actor under the name and returns its PID after its Init.
//
// When an actor of type T holds the name, SpawnNamed returns that actor and
// the factory does not run. The name is free again once the actor has ended.
// Each actor type has its own names.
//
// An actor that loses its name to another process gets OnActorNameConflict,
// which ends it unless the actor has its own method of that name.
func SpawnNamed[T actor.HasActor, P actor.CallbackWitness[T]](lv Ctx, factory func() (*T, error), name string) (PID, error) {
	return actor.SpawnNamed[T, P](lv, factory, name) //nolint:wrapcheck // the actor system names the spawn
}

// Whereis returns the actor of type T that holds the name, and false for a name that no T holds.
func Whereis[T actor.HasActor](lv Ctx, name string) (PID, bool, error) {
	return actor.Whereis[T](lv, name) //nolint:wrapcheck // the actor system names the lookup
}

// Kill ends the actor after the handler that runs at that moment; its queued messages do not run.
//
// A caller that waits for the actor gets ErrNoProcess. Kill returns
// ErrNoProcess for a PID without a process, and an error for a view's PID.
func Kill(lv Ctx, pid PID) error {
	return livectx.Kill(lv, pid) //nolint:wrapcheck // the actor system names the kill
}
