// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package bennu

import (
	"context"

	"github.com/bilus/bennu/internal/livectx"
)

// Ctx is the interpreter's context, with information about the view's process.
type Ctx = livectx.Ctx

// ComponentID is a component's id: the value of Ctx.ID.
type ComponentID = livectx.ID

// NewCtx creates a context for a dead render or a connected process.
func NewCtx(ctx context.Context, connected bool) Ctx {
	return livectx.New(ctx, connected)
}
