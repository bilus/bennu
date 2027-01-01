package bennu

import (
	"net/url"

	"github.com/bilus/bennu/internal/livectx"
)

// Params gives OnMount the request's data: path values, session and URL.
type Params = livectx.Params

// NewParams creates the data that OnMount receives for the route pattern and URL, so a test can call OnMount.
func NewParams(pattern string, u *url.URL, session map[string]string) Params {
	return livectx.NewParams(pattern, u, session)
}
