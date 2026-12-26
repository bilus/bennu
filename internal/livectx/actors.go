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

// WithSubscriber returns lv with the page that Subscribe registers.
func WithSubscriber(lv Ctx, page actorsys.Subscriber) Ctx {
	lv.subscriber = page
	return lv
}

// Subscribe queues the topic's later calls for the page of lv.
// It does nothing in an HTTP render, which has no page to call.
func Subscribe(lv Ctx, topic actorsys.TopicAddress) error {
	if lv.subscriber == nil {
		return nil
	}
	if lv.actors == nil {
		return errNoActors
	}
	return lv.actors.Subscribe(topic, lv.subscriber) //nolint:wrapcheck // the actor system names the call
}

// actorSystem is what a context needs from the engine that runs actors.
type actorSystem interface {
	Call(ctx context.Context, to actorsys.ActorAddress, m actorsys.Message) (any, error)
	Send(ctx context.Context, to actorsys.ActorAddress, m actorsys.Message) error
	Broadcast(topic actorsys.TopicAddress, m actorsys.Message) (int, error)
	Subscribe(topic actorsys.TopicAddress, sub actorsys.Subscriber) error
}

var errNoActors = errors.New("livectx: the context has no actor system")
