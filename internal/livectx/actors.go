package livectx //nolint:revive // ctx.go holds the package comment

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/pkg/bus"
)

// WithActors returns lv with the actor system that Call and Cast reach.
func WithActors(lv Ctx, actors actorSystem) Ctx {
	lv.actors = actors
	return lv
}

// WithCause returns a copy of lv with the cause for outgoing messages.
func WithCause(lv Ctx, cause bus.Cause) Ctx {
	lv.cause = cause
	return lv
}

// System returns the actor system of lv, or nil outside an engine.
func System(lv Ctx) any {
	if lv.actors == nil {
		return nil
	}
	return lv.actors
}

// DefaultCallTimeout is how long a call waits for its reply, as in OTP and ergo.
const DefaultCallTimeout = 5 * time.Second

// Call runs the named handler of the actor at to and returns its reply.
// It waits for the call timeout of lv at most, with the lookup of a name.
func Call(lv Ctx, to actorsys.ActorAddress, m actorsys.Message) (any, error) {
	if lv.actors == nil {
		return nil, errNoActors
	}
	ctx, cancel := context.WithTimeout(lv.Context, cmp.Or(lv.callTimeout, DefaultCallTimeout))
	defer cancel()
	pid, err := processAt(ctx, lv.actors, to)
	if err != nil {
		return nil, fmt.Errorf("livectx: call %s: %w", m.Name, err)
	}
	m.Cause = lv.cause
	return lv.actors.Call(ctx, pid, m) //nolint:wrapcheck // the actor system names the call
}

// Cast queues the named handler of the actor at to and returns before it runs.
func Cast(lv Ctx, to actorsys.ActorAddress, m actorsys.Message) error {
	if lv.actors == nil {
		return errNoActors
	}
	pid, err := processAt(lv.Context, lv.actors, to)
	if err != nil {
		return fmt.Errorf("livectx: cast %s: %w", m.Name, err)
	}
	m.Cause = lv.cause
	return lv.actors.Cast(lv.Context, pid, m) //nolint:wrapcheck // the actor system names the call
}

// Broadcast queues the message for each subscriber of the topic.
func Broadcast(lv Ctx, topic actorsys.TopicAddress, m actorsys.Message) error {
	if lv.actors == nil {
		return errNoActors
	}
	m.Cause = lv.cause
	return lv.actors.Broadcast(topic, m) //nolint:wrapcheck // the actor system names the call
}

// Subscribe queues the topic's later messages for the process sub.
func Subscribe(lv Ctx, topic bus.Topic, sub actorsys.PID) error {
	if lv.actors == nil {
		return errNoActors
	}
	return lv.actors.Subscribe(topic, sub) //nolint:wrapcheck // the actor system names the call
}

// Kill ends the actor to after the handler that runs at that moment.
func Kill(lv Ctx, to actorsys.PID) error {
	if lv.actors == nil {
		return errNoActors
	}
	return lv.actors.Kill(to) //nolint:wrapcheck // the actor system names the kill
}

// actorSystem is what a context needs from the engine that runs actors.
type actorSystem interface {
	Call(ctx context.Context, to actorsys.PID, m actorsys.Message) (any, error)
	Cast(ctx context.Context, to actorsys.PID, m actorsys.Message) error
	Broadcast(topic actorsys.TopicAddress, m actorsys.Message) error
	Subscribe(topic bus.Topic, sub actorsys.PID) error
	Kill(to actorsys.PID) error
	Whereis(ctx context.Context, spec, name string) (holder actorsys.PID, held bool, err error)
}

// processAt returns the process that a message to the address reaches at this moment.
func processAt(ctx context.Context, actors actorSystem, to actorsys.ActorAddress) (actorsys.PID, error) {
	if to.Name == "" {
		return to.PID, nil
	}
	holder, held, err := actors.Whereis(ctx, to.Spec, to.Name)
	if err != nil {
		return actorsys.PID{}, err //nolint:wrapcheck // the actor system names the lookup
	}
	if !held {
		return actorsys.PID{}, fmt.Errorf("no %s is registered under %q: %w", to.Spec, to.Name, actorsys.ErrNoProcess)
	}
	return holder, nil
}

var errNoActors = errors.New("livectx: the context has no actor system")
