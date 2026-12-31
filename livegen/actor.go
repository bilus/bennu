package livegen //nolint:revive // event.go holds the package comment

import (
	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
)

// PID identifies one running actor or view; it is bennu.PID.
type PID = actorsys.PID

// ActorAddress tells Call and Cast which actor they reach.
type ActorAddress = actorsys.ActorAddress

// NewActorAddress addresses the T registered under the name, or the process pid without a name.
func NewActorAddress[T HasActor](pid PID, name string) ActorAddress {
	return actor.NewAddress[T](pid, name)
}

// Call runs the named handler of the actor at to and returns its reply.
// R is any for a handler that returns an error alone.
func Call[R any](lv livectx.Ctx, to ActorAddress, method string, args ...any) (R, error) {
	return actor.Call[R](lv, to, method, args)
}

// Broadcast queues the named method for each subscriber of the topic of type T at name.
func Broadcast[T any](lv livectx.Ctx, name, method string, args ...any) error {
	return actor.Broadcast[T](lv, name, method, args)
}

// HasActor identifies a type that is an actor, by embedding bennu.Actor.
type HasActor = actor.HasActor

// Subscribe queues the later messages of the topic of type T at name for the process of state.
// It does nothing in an HTTP render.
func Subscribe[T any](lv livectx.Ctx, name string, state HasActor) error {
	return actor.Subscribe[T](lv, name, state) //nolint:wrapcheck // the actor system names the call
}

// Cast queues the named handler of the actor at to and returns before it runs.
// An error on another node is logged there and not returned.
func Cast(lv livectx.Ctx, to ActorAddress, method string, args ...any) error {
	return actor.Cast(lv, to, method, args) //nolint:wrapcheck // the actor system names the call
}
