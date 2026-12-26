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

// actorSystem is what a context needs from the engine that runs actors.
type actorSystem interface {
	Call(ctx context.Context, to actorsys.ActorAddress, m actorsys.Message) (any, error)
	Send(ctx context.Context, to actorsys.ActorAddress, m actorsys.Message) error
}

var errNoActors = errors.New("livectx: the context has no actor system")
