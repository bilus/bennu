package livectx

import "net/url"

// Params gives a mount function the request's data, so mount can build the state without acting.
type Params struct {
	// URL is the page's original URL from the dead render.
	URL *url.URL

	pathValues map[string]string
	session    map[string]string
	connected  bool
}

// ParamsOf returns the request's data that lv holds.
func ParamsOf(lv Ctx) Params {
	return Params{URL: lv.URL, pathValues: lv.pathValues, session: lv.session, connected: lv.connected}
}

// Connected reports whether a socket is open: false on the dead render, true on a join.
func (p Params) Connected() bool { return p.connected }

// PathValue returns the value that the route's {name} wildcard matched, or "".
func (p Params) PathValue(name string) string { return p.pathValues[name] }

// Session returns the session value under key, or "" without such a key.
func (p Params) Session(key string) string { return p.session[key] }
