package livectx //nolint:revive // ctx.go holds the package comment

import (
	"context"
	"errors"

	"github.com/bilus/bennu/internal/actorsys"
)

// WithActors returns lv with the actor system that Call and Send reach.
func WithActors(lv Ctx, actors actorSystem) Ctx {
	lv.actors = actors
	return lv
}

// System returns the actor system of lv, or nil outside an engine.
func System(lv Ctx) any {
	if lv.actors == nil {
		return nil
	}
	return lv.actors
}

// Call runs the named handler of the actor at to and returns its reply.
func Call(lv Ctx, to actorsys.ActorAddress, m actorsys.Message) (any, error) {
	if lv.actors == nil {
		return nil, errNoActors
	}
	return lv.actors.Call(lv.Context, to, m) //nolint:wrapcheck // the actor system names the call
}

// Send queues the named handler of the actor at to and returns before it runs.
func Send(lv Ctx, to actorsys.ActorAddress, m actorsys.Message) error {
	if lv.actors == nil {
		return errNoActors
	}
	return lv.actors.Send(lv.Context, to, m) //nolint:wrapcheck // the actor system names the call
}

// Broadcast queues the message for each subscriber of the topic and returns how many took it.
func Broadcast(lv Ctx, topic actorsys.TopicAddress, m actorsys.Message) (int, error) {
	if lv.actors == nil {
		return 0, errNoActors
	}
	return lv.actors.Broadcast(topic, m) //nolint:wrapcheck // the actor system names the call
}

// Subscribe queues the topic's later messages for the process sub.
func Subscribe(lv Ctx, topic actorsys.TopicAddress, sub actorsys.PID) error {
	if lv.actors == nil {
		return errNoActors
	}
	return lv.actors.Subscribe(topic, sub) //nolint:wrapcheck // the actor system names the call
}

// actorSystem is what a context needs from the engine that runs actors.
type actorSystem interface {
	Call(ctx context.Context, to actorsys.ActorAddress, m actorsys.Message) (any, error)
	Send(ctx context.Context, to actorsys.ActorAddress, m actorsys.Message) error
	Broadcast(topic actorsys.TopicAddress, m actorsys.Message) (int, error)
	Subscribe(topic actorsys.TopicAddress, sub actorsys.PID) error
}

var errNoActors = errors.New("livectx: the context has no actor system")
