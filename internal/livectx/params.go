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
	return Params{URL: u, pathValues: pathValues(pattern, u), session: session}
}

// PathValue returns the value that the route's {name} wildcard matched, or "".
// As with URL, check access to it.
func (p Params) PathValue(name string) string { return p.pathValues[name] }

// Session returns the session value under key, or "" without such a key.
// A page has a session once WithSession registers its read.
func (p Params) Session(key string) string { return p.session[key] }

// pathValues returns the decoded values of the pattern's wildcards, as in http.Request.PathValue.
// NOTE: It splits the escaped path, since a value can contain an escaped slash.
func pathValues(pattern string, u *url.URL) map[string]string {
	values := map[string]string{}
	_, pattern, _ = strings.Cut(pattern, "/") // the part before the slash is a method or a host
	segs := strings.Split(strings.TrimPrefix(u.EscapedPath(), "/"), "/")
	for i, part := range strings.Split(pattern, "/") {
		if i >= len(segs) {
			break
		}
		if len(part) < 2 || part[0] != '{' || part[len(part)-1] != '}' || part == "{$}" {
			continue
		}
		name := part[1 : len(part)-1]
		if tail, ok := strings.CutSuffix(name, "..."); ok {
			values[tail] = unescapePath(strings.Join(segs[i:], "/"))
			break
		}
		values[name] = unescapePath(segs[i])
	}
	return values
}

// unescapePath decodes the percent escapes of s. It returns s unchanged if one is malformed.
func unescapePath(s string) string {
	decoded, err := url.PathUnescape(s)
	if err != nil {
		return s
	}
	return decoded
}
