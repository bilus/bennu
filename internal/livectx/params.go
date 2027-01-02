package livectx

import (
	"net/url"
	"strings"
)

// Params gives OnMount and OnParams the request's data.
type Params struct {
	// URL is the path and the query of the page. The browser can send any URL of the
	// view's route over the WebSocket, without HTTP middleware, so check access to its values.
	URL *url.URL

	// pathValues holds the values of the route pattern's wildcards.
	pathValues map[string]string

	// session holds the session values by key.
	session map[string]string
}

// NewParams returns the data of a request for u, which matched the route pattern.
func NewParams(pattern string, u *url.URL, session map[string]string) Params {
	return Params{URL: u, pathValues: pathValues(pattern, u.Path), session: session}
}

// PathValue returns the value that the route's {name} wildcard matched, or "".
// As with URL, check access to it.
func (p Params) PathValue(name string) string { return p.pathValues[name] }

// Session returns the session value under key, or "" without such a key.
// A page has a session once WithSession registers its read.
func (p Params) Session(key string) string { return p.session[key] }

// pathValues matches path against a route pattern: names come from the
// pattern's wildcards, values from the path. A {name...} tail takes the
// joined rest, and {$} takes nothing.
func pathValues(pattern, path string) map[string]string {
	values := map[string]string{}
	segs := segments(path)
	for i, part := range segments(pattern) {
		if len(part) < 2 || part[0] != '{' || part[len(part)-1] != '}' {
			continue
		}
		name := part[1 : len(part)-1]
		if wild, ok := strings.CutSuffix(name, "..."); ok {
			if i < len(segs) {
				values[wild] = strings.Join(segs[i:], "/")
			}
			return values
		}
		if name != "$" && i < len(segs) {
			values[name] = segs[i]
		}
	}
	return values
}

// segments splits a path or a route pattern at its inner slashes.
func segments(path string) []string {
	return strings.Split(strings.Trim(path, "/"), "/")
}
