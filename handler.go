// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package bennu

import (
	"io"
	"log"
	"net/http"
	"reflect"

	"github.com/bilus/bennu/internal/tree"
)

// Handler serves a stateful live page at the route pattern, and returns the
// mux pattern to register it under along with the handler itself:
// mux.Handle(app.Handler(...)). page is the tree function the bennu CLI writes
// for the page's template. The pattern identifies the page in its
// session tokens, so two pages cannot share one. Mount builds the state from
// the request's data and runs on the GET, on the join, and on every reconnect.
// A state's optional OnMount(lv Ctx, p Params) error runs after each mount, to load, call or subscribe.
func (app App) Handler[T any](
	pattern string,
	page func(lv Ctx, state *T) (*tree.Tree, error),
	mount func(Params) (*T, error),
	options ...Option,
) (string, http.Handler) {
	return newViewHandler(app, pattern, reflect.TypeFor[*T](),
		func(lv Ctx, state any) (*tree.Tree, error) { return page(lv, state.(*T)) },
		func(p Params) (any, error) { return mount(p) },
		options)
}

// newViewHandler implements App.Handler. It registers
// the view under name for later joins and serves its first request at the
// mux pattern GET name. The name identifies the view in session tokens and
// supplies the input for its container ID.
func newViewHandler(
	app App,
	name string,
	state reflect.Type,
	render func(lv Ctx, state any) (*tree.Tree, error),
	mount func(Params) (any, error),
	options []Option,
) (string, http.Handler) {
	view := newView(name, state, render, mount)
	for _, opt := range options {
		opt(view)
	}
	app.engine.RegisterView(name, view)
	return "GET " + name, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, err := view.readSession(r)
		if err != nil {
			log.Printf("live: session of %s: %v", name, err)
			internalError(w)
			return
		}
		body, err := app.engine.DeadRender(r.Context(), name, r.URL, session)
		if err != nil && body == "" {
			internalError(w)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err != nil {
			// Devtools shows the crash in this development response.
			w.WriteHeader(http.StatusInternalServerError)
		}
		// write errors mean the client left
		_, _ = io.WriteString(w, layout(body, app.assetsPath, app.socketPath))
	})
}

// internalError serves the status 500 reason phrase as HTML, hiding the error text.
func internalError(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	// write errors mean the client left
	_, _ = io.WriteString(w, http.StatusText(http.StatusInternalServerError))
}
