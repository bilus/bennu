package actor

import (
	"fmt"
	"reflect"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
)

// NewAddress addresses the T registered under the name, or the process pid without a name.
func NewAddress[T HasActor](pid actorsys.PID, name string) actorsys.ActorAddress {
	if name == "" {
		return actorsys.ActorAddress{PID: pid, Name: "", Spec: ""}
	}
	return actorsys.ActorAddress{PID: pid, Name: name, Spec: SpecName[T]()}
}

// Call runs the named handler of the actor at to and returns its reply.
// R is any for a handler that returns an error alone.
func Call[R any](lv livectx.Ctx, to actorsys.ActorAddress, method string, args []any) (R, error) {
	var none R
	v, err := livectx.Call(lv, to, actorsys.Message{Name: method, Args: args, ResultType: reflect.TypeFor[R]()})
	if v == nil {
		return none, err //nolint:wrapcheck // the actor system names the call
	}
	reply, ok := v.(R)
	if !ok && err == nil {
		return none, fmt.Errorf("actor: handler %s replied with a %T, not a %v", method, v, reflect.TypeFor[R]())
	}
	return reply, err //nolint:wrapcheck // the actor system names the call
}

// Cast queues the named handler of the actor at to and returns before it runs.
func Cast(lv livectx.Ctx, to actorsys.ActorAddress, method string, args []any) error {
	return livectx.Cast(lv, to, actorsys.Message{Name: method, Args: args}) //nolint:wrapcheck // the actor system names the call
}
