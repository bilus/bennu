package bennu

import (
	"context"
	"net/url"

	"github.com/bilus/bennu/internal/livectx"
)

// Params gives OnMount the request's data: path values, session, URL and connection.
type Params = livectx.Params

// NewParams creates the data that OnMount receives for the route pattern and URL, so a test can call OnMount.
func NewParams(pattern string, u *url.URL, session map[string]string, connected bool) Params {
	return livectx.ParamsOf(livectx.New(context.Background(), pattern, u, session, connected))
}
