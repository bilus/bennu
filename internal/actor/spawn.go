package actor //nolint:revive // spec.go holds the package comment

import (
	"errors"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
)

// Spawn starts an actor with factory's result as its state and returns after its Init.
// It returns the error of the factory or of Init, and then no process stays.
func Spawn[T HasActor](lv livectx.Ctx, factory func() (*T, error)) (actorsys.PID, error) {
	sys, ok := livectx.System(lv).(spawner)
	if !ok {
		return 0, errors.New("actor: spawn: the context has no actor system")
	}
	spec, err := NewSpec(func(livectx.Ctx, string) (*T, error) { return factory() })
	if err != nil {
		return 0, err
	}
	return sys.Spawn(spec) //nolint:wrapcheck // the actor system names the spawn
}

// spawner is what Spawn needs from an actor system.
type spawner interface {
	Spawn(spec Spec) (actorsys.PID, error)
}
