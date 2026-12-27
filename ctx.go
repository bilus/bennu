// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package bennu

import (
	"context"
	"net/url"

	"github.com/bilus/bennu/internal/livectx"
)

// Ctx is the interpreter's context, containing additional information
// about the live page's process, in addition to the state struct.
type Ctx = livectx.Ctx

// Params gives a mount function the request's data: path values, session, URL and connection.
type Params = livectx.Params

// ComponentID is a component's id: the value of Ctx.ID.
type ComponentID = livectx.ID

// NewCtx creates a context for a dead render or a connected process.
func NewCtx(ctx context.Context, pattern string, u *url.URL, session map[string]string, connected bool) Ctx {
	return livectx.New(ctx, pattern, u, session, connected)
}

// NewParams creates the data that a mount receives for the route pattern and URL, so a test can call a mount.
func NewParams(pattern string, u *url.URL, session map[string]string, connected bool) Params {
	return livectx.ParamsOf(livectx.New(context.Background(), pattern, u, session, connected))
}
