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
func Call(lv Ctx, to actorsys.ActorAddress, method string, args []any) (any, error) {
	if lv.actors == nil {
		return nil, errNoActors
	}
	return lv.actors.Call(lv.Context, to, method, args) //nolint:wrapcheck // the actor system names the call
}

// Send queues the named handler of the actor at to and returns before it runs.
func Send(lv Ctx, to actorsys.ActorAddress, method string, args []any) error {
	if lv.actors == nil {
		return errNoActors
	}
	return lv.actors.Send(lv.Context, to, method, args) //nolint:wrapcheck // the actor system names the call
}

// actorSystem is what a context needs from the engine that runs actors.
type actorSystem interface {
	Call(ctx context.Context, to actorsys.ActorAddress, method string, args []any) (any, error)
	Send(ctx context.Context, to actorsys.ActorAddress, method string, args []any) error
}

var errNoActors = errors.New("livectx: the context has no actor system")
