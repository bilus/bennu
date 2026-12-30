package actor //nolint:revive // spec.go holds the package comment

import (
	"context"
	"errors"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
)

// Spawn starts an actor with factory's result as its state and returns after its Init.
// It returns the error of the factory or of Init, and then no process stays.
// It does not compile for an actor whose Init or OnActorNameConflict has another signature than Actor's.
func Spawn[T HasActor, P CallbackWitness[T]](lv livectx.Ctx, factory func() (*T, error)) (actorsys.PID, error) {
	sys, ok := livectx.System(lv).(spawner)
	if !ok {
		return actorsys.PID{}, errors.New("actor: spawn: the context has no actor system")
	}
	spec, err := NewSpec[livectx.Ctx](factory)
	if err != nil {
		return actorsys.PID{}, err
	}
	return sys.Spawn(spec) //nolint:wrapcheck // the actor system names the spawn
}

// SpawnNamed starts an actor under the name, unless an actor of type T is registered under it, and returns that actor.
// The factory runs for the caller that got the name alone, and that caller gets true.
// It does not compile for an actor whose Init or OnActorNameConflict has another signature than Actor's.
func SpawnNamed[T HasActor, P CallbackWitness[T]](lv livectx.Ctx, factory func() (*T, error), name string) (holder actorsys.PID, started bool, err error) {
	sys, ok := livectx.System(lv).(spawner)
	if !ok {
		return actorsys.PID{}, false, errors.New("actor: spawn: the context has no actor system")
	}
	spec, err := NewSpec[livectx.Ctx](factory)
	if err != nil {
		return actorsys.PID{}, false, err
	}
	return sys.SpawnNamed(lv.Context, spec, name) //nolint:wrapcheck // the actor system names the spawn
}

// Whereis returns the actor of type T that is registered under the name.
// It returns false for a free name, and false if the actor exists but is not T.
func Whereis[T HasActor](lv livectx.Ctx, name string) (actorsys.PID, bool, error) {
	sys, ok := livectx.System(lv).(spawner)
	if !ok {
		return actorsys.PID{}, false, errors.New("actor: whereis: the context has no actor system")
	}
	return sys.Whereis(lv.Context, SpecName[T](), name) //nolint:wrapcheck // the actor system names the lookup
}

// spawner is what Spawn, SpawnNamed and Whereis need from an actor system.
type spawner interface {
	Spawn(spec Spec) (actorsys.PID, error)
	SpawnNamed(ctx context.Context, spec Spec, name string) (holder actorsys.PID, started bool, err error)
	Whereis(ctx context.Context, spec, name string) (actorsys.PID, bool, error)
}
