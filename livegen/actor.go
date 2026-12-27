package livegen //nolint:revive // event.go holds the package comment

import (
	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/livectx"
)

// Call runs the named handler of the actor of type A at key and returns its reply.
// R is any for a handler that returns an error alone.
func Call[A, R any](lv livectx.Ctx, key, method string, args ...any) (R, error) {
	return actor.Call[A, R](lv, key, method, args)
}

// Broadcast queues the named method for each subscriber of the topic of type T at name.
// It returns how many subscribers took the message.
func Broadcast[T any](lv livectx.Ctx, name, method string, args ...any) (int, error) {
	return actor.Broadcast[T](lv, name, method, args)
}

// HasActor identifies a type that is an actor, by embedding bennu.Actor.
type HasActor = actor.HasActor

// Subscribe queues the later messages of the topic of type T at name for the process of state.
// It does nothing in an HTTP render.
func Subscribe[T any](lv livectx.Ctx, name string, state HasActor) error {
	return actor.Subscribe[T](lv, name, state) //nolint:wrapcheck // the actor system names the call
}

// Send queues the named handler of the actor of type A at key and returns before it runs.
func Send[A any](lv livectx.Ctx, key, method string, args ...any) error {
	return actor.Send[A](lv, key, method, args)
}
