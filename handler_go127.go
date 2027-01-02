//go:build go1.27

package bennu

import (
	"net/http"
	"reflect"

	"github.com/bilus/bennu/internal/tree"
)

// Handler serves a stateful live page at the route pattern, and returns the
// mux pattern to register it under along with the handler itself:
// mux.Handle(app.Handler(...)). page is the tree function the bennu CLI writes
// for the page's template. The pattern identifies the page in its
// session tokens, so two pages cannot share one. The factory builds a new
// state on the GET, on the join, and on every reconnect. The state's optional
// OnMount(lv Ctx, p Params) error runs after it, to read the request, load,
// call or subscribe. The optional OnParams(lv Ctx, p Params) error runs after
// OnMount, to load what the URL selects, and again when a patch link, Back or
// Forward leads to another URL of the same route. A patch within the
// route needs it. The optional OnUnmount(lv Ctx) runs once for each state that
// started without an error of OnMount: after the GET's render, and when the
// connected page ends. Its lv lasts 5 seconds and can still call actors. It
// does not run if the program exits without App.Stop. Any of these methods with
// a wrong signature fails every request.
func (app App) Handler[T any](
	pattern string,
	page func(lv Ctx, state *T) (*tree.Tree, error),
	factory func() (*T, error),
	options ...Option,
) (string, http.Handler) {
	return app.LiveSession("").Handler(pattern, page, factory, options...)
}

// Handler registers a view in this group. See [App.Handler] for the details.
func (group LiveSession) Handler[T any](
	pattern string,
	page func(lv Ctx, state *T) (*tree.Tree, error),
	factory func() (*T, error),
	options ...Option,
) (string, http.Handler) {
	return newViewHandler(group, pattern, reflect.TypeFor[*T](),
		func(lv Ctx, state any) (*tree.Tree, error) { return page(lv, state.(*T)) },
		func() (any, error) { return factory() },
		options)
}
