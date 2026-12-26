package livegen //nolint:revive // event.go holds the package comment

import (
	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/livectx"
)

// Call runs the named handler of the actor of type A at key and returns its reply.
// R is any for a handler that returns an error alone.
func Call[A, R any](lv livectx.Ctx, key, method string, args ...any) (R, error) {
	return actor.Call[A, R](lv, key, method, args)
}

// Send queues the named handler of the actor of type A at key and returns before it runs.
func Send[A any](lv livectx.Ctx, key, method string, args ...any) error {
	return actor.Send[A](lv, key, method, args)
}
