// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package bennu

import (
	"fmt"
	"net/http"
	"reflect"

	"github.com/a-h/templ"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/tree"
)

// view stores the callbacks and settings for a registered view.
type view struct {
	// name identifies the view in signed tokens. For pages, it is the route
	// pattern used to reconstruct path values during a join.
	name string
	// state is the type of the state that factory returns: a pointer to a struct.
	// TODO(bilus): Consider unifying views and regular actors.
	state   reflect.Type
	factory func() (any, error)
	render  func(lv Ctx, state any) (*tree.Tree, error)
	// session is the WithSession read, or nil.
	session func(*http.Request) (map[string]string, error)
}

// newView creates a named view with a render callback and a factory of its state.
func newView(name string, state reflect.Type, render func(lv Ctx, state any) (*tree.Tree, error), factory func() (any, error)) *view {
	return &view{name: name, state: state, factory: factory, render: render}
}

// readSession calls the configured session reader for the HTTP request.
// It returns an empty map when the view has no reader.
func (v *view) readSession(r *http.Request) (map[string]string, error) {
	if v.session == nil {
		return map[string]string{}, nil
	}
	return v.session(r)
}

// New returns a new state from the view's factory, or an error for a state type that ValidateStateType refuses.
func (v *view) New() (any, error) {
	if err := interpreter.ValidateStateType(v.state); err != nil {
		return nil, err
	}
	state, err := v.factory()
	if err != nil {
		return nil, fmt.Errorf("factory: %w", err)
	}
	return state, nil
}

// Render builds the state's tree with a newly initialized templ context.
func (v *view) Render(lv Ctx, state any) (*tree.Tree, error) {
	lv = lv.WithContext(templ.InitializeContext(lv))
	return v.render(lv, state)
}

// HandleClientEvent dispatches the event to a handler on state and
// returns that state for rendering.
func (v *view) HandleClientEvent(lv Ctx, state any, e event.ClientEvent) (any, error) {
	return state, event.DispatchClientEvent(lv, state, e)
}

// HandlerParams returns the parameter types of the state's method that a message names, after the context.
// NOTE: HandleActorMessage runs that method, so both read it from the state's type.
func (v *view) HandlerParams(method string) ([]reflect.Type, bool) {
	if interpreter.IsCallback(method) {
		return nil, false
	}
	return actor.HandlerParams[Ctx](v.state, method)
}

// devtoolsView ignores the debug events for which its state has no method.
type devtoolsView struct{ *view }

// HandleActorMessage drops a cast without a handler, where a page would end.
func (v devtoolsView) HandleActorMessage(lv Ctx, state any, e event.ActorMessage) (any, error) {
	if _, ok := v.HandlerParams(e.Message.Name); !ok && !e.Message.ExpectsReply() {
		return state, nil
	}
	return v.view.HandleActorMessage(lv, state, e)
}

// HandleActorMessage runs the state's method that a message names.
// A sender that waits gets the method's result, also its error, and the view goes on.
// It returns the state for rendering.
func (v *view) HandleActorMessage(lv Ctx, state any, e event.ActorMessage) (any, error) {
	m := e.Message
	reply, err := dispatch(lv, state, m)
	if m.ExpectsReply() {
		m.Reply(reply, err)
		return state, nil
	}
	return state, err
}

// dispatch runs the state's handler that the message names, and refuses a method that bennu itself calls.
func dispatch(lv Ctx, state any, m actorsys.Message) (any, error) {
	if interpreter.IsCallback(m.Name) {
		return nil, fmt.Errorf("a %T has no handler %s: %w", state, m.Name, ErrBadCall)
	}
	return actor.Dispatch(lv, state, m) //nolint:wrapcheck // Dispatch names the state and the handler
}
