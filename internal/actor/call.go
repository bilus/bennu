package actor

import (
	"fmt"
	"reflect"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
)

// Call runs the named handler of the actor of type A at key and returns its reply.
// R is any for a handler that returns an error alone.
func Call[A, R any](lv livectx.Ctx, key, method string, args []any) (R, error) {
	var reply R
	v, err := livectx.Call(lv, addressOf[A](key), actorsys.Message{Name: method, Args: args})
	if err != nil || v == nil {
		return reply, err //nolint:wrapcheck // the actor system names the call
	}
	reply, ok := v.(R)
	if !ok {
		return reply, fmt.Errorf("actor: handler %s replied with a %T, not a %v", method, v, reflect.TypeFor[R]())
	}
	return reply, nil
}

// Send queues the named handler of the actor of type A at key and returns before it runs.
func Send[A any](lv livectx.Ctx, key, method string, args []any) error {
	return livectx.Send(lv, addressOf[A](key), actorsys.Message{Name: method, Args: args}) //nolint:wrapcheck // the actor system names the call
}

// addressOf returns the address of the actor of type A at key.
func addressOf[A any](key string) actorsys.ActorAddress {
	return actorsys.ActorAddress{Spec: nameOf(reflect.TypeFor[A]()), Key: key}
}
