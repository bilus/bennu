//go:build !go1.27

package bennu

import (
	"fmt"
	"net/http"
	"reflect"

	"github.com/bilus/bennu/internal/tree"
)

// Handler serves a stateful live page at the route pattern, and returns the
// mux pattern to register it under along with the handler itself:
// mux.Handle(app.Handler(...)). page is a func(Ctx, *T) (*tree.Tree, error),
// the tree function the bennu CLI writes for the page's template, and factory
// is a func() (*T, error) for the same T. Before Go 1.27 a method has no type
// parameters, so Handler checks both types when the program registers the
// route, and panics on a wrong one. The state's optional OnMount(lv Ctx,
// p Params) error runs after the factory, and the optional OnParams(lv Ctx,
// p Params) error after OnMount, and again when a patch link, Back or Forward
// leads to another URL of the same route. A patch within the route needs it.
// The optional OnUnmount(lv Ctx) runs once for each state that started without
// an error of OnMount: after the GET's render, and when the connected page
// ends. Its lv lasts 5 seconds and can still call actors. It does not run if
// the program exits without App.Stop. Any of these methods with a wrong
// signature fails every request.
func (app App) Handler(pattern string, page any, factory any, options ...Option) (string, http.Handler) {
	return app.LiveSession("").Handler(pattern, page, factory, options...)
}

// Handler registers a view in this group. See [App.Handler] for the details.
func (group LiveSession) Handler(pattern string, page any, factory any, options ...Option) (string, http.Handler) {
	pv := reflect.ValueOf(page)
	pt := pv.Type()
	if pt.Kind() != reflect.Func || pt.NumIn() != 2 || pt.In(0) != reflect.TypeFor[Ctx]() || pt.NumOut() != 2 ||
		pt.Out(0) != reflect.TypeFor[*tree.Tree]() || pt.Out(1) != reflect.TypeFor[error]() || pt.In(1).Kind() != reflect.Pointer {
		panic(fmt.Sprintf("live: Handler: page must be func(bennu.Ctx, *T) (*tree.Tree, error), got %T", page))
	}
	stateType := pt.In(1) // *T

	fv := reflect.ValueOf(factory)
	ft := fv.Type()
	if ft.Kind() != reflect.Func || ft.NumIn() != 0 ||
		ft.NumOut() != 2 || ft.Out(0) != stateType || ft.Out(1) != reflect.TypeFor[error]() {
		panic(fmt.Sprintf("live: Handler: factory must be func() (%s, error) to pair with page, got %T",
			stateType, factory))
	}
	view := func(lv Ctx, state any) (*tree.Tree, error) {
		out := pv.Call([]reflect.Value{reflect.ValueOf(lv), reflect.ValueOf(state)})
		var err error
		if !out[1].IsNil() {
			err = out[1].Interface().(error)
		}
		return out[0].Interface().(*tree.Tree), err
	}
	newState := func() (any, error) {
		out := fv.Call(nil)
		var err error
		if !out[1].IsNil() {
			err = out[1].Interface().(error)
		}
		return out[0].Interface(), err
	}
	return newViewHandler(group, pattern, stateType, view, newState, options)
}
