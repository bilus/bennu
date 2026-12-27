package actor

import (
	"fmt"
	"reflect"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
)

// Call runs the named handler of the process to and returns its reply.
// R is any for a handler that returns an error alone.
func Call[R any](lv livectx.Ctx, to actorsys.PID, method string, args []any) (R, error) {
	var reply R
	v, err := livectx.Call(lv, to, actorsys.Message{Name: method, Args: args})
	if err != nil || v == nil {
		return reply, err //nolint:wrapcheck // the actor system names the call
	}
	reply, ok := v.(R)
	if !ok {
		return reply, fmt.Errorf("actor: handler %s replied with a %T, not a %v", method, v, reflect.TypeFor[R]())
	}
	return reply, nil
}

// Send queues the named handler of the process to and returns before it runs.
func Send(lv livectx.Ctx, to actorsys.PID, method string, args []any) error {
	return livectx.Send(lv, to, actorsys.Message{Name: method, Args: args}) //nolint:wrapcheck // the actor system names the call
}
