// Package actor describes actor types and turns a proxy's call into a request.
package actor

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/pkg/bus"
)

// errFormerInit refuses the former name of OnInit, which would silently become a handler.
var errFormerInit = errors.New("rename it to OnInit, which runs at the actor's start")

// Spec describes the configuration of an actor.
type Spec struct {
	name     string
	handlers map[string]handler
	start    func(lv any, self actorsys.PID) (DispatchFn, error)
}

// DispatchFn runs the named handler of one started actor.
// It returns the handler's reply, nil without one, and the handler's error unchanged.
type DispatchFn func(lv any, m actorsys.Message) (any, error)

// DispatchMode says how a caller reaches a handler.
type DispatchMode int

// The modes of dispatch.
const (
	DispatchNone DispatchMode = iota // no handler of this name
	DispatchCast                     // queued: the caller does not wait
	DispatchCall                     // the caller waits for the handler's result
)

// NewSpec returns the spec of the actors that factory creates.
// The spec's name is the package path and the name of T.
// A method of *T that takes a C first is a handler, except a callback:
// the spec calls OnInit once at the actor's start, and OnActorNameConflict for the message of NameConflictMessage.
// It returns an error for a handler with an unsupported signature, and for an Init with the signature of OnInit.
func NewSpec[C any, T HasActor](factory func() (*T, error)) (Spec, error) {
	actor := reflect.TypeFor[*T]()
	if actor.Elem().Name() == "" {
		return Spec{}, fmt.Errorf("actor spec: %v is not a pointer to a named type", actor)
	}
	name := nameOf(actor.Elem())
	if _, ok := any((*T)(nil)).(interface{ Init(lv C) error }); ok {
		return Spec{}, fmt.Errorf("actor spec %s: method Init: %w", name, errFormerInit)
	}
	handlers := map[string]handler{}
	for i := range actor.NumMethod() {
		m := actor.Method(i)
		if IsCallback(m.Name) || m.Type.NumIn() < 2 || m.Type.In(1) != reflect.TypeFor[C]() { // the receiver comes first
			continue
		}
		h, err := handlerOf(m)
		if err != nil {
			return Spec{}, fmt.Errorf("actor spec %s: method %s: %w", name, m.Name, err)
		}
		handlers[m.Name] = h
	}
	handlers[nameConflictMessage] = handler{
		fn: reflect.ValueOf(func(a *T, lv C, conflict bus.NameConflict) {
			if h, ok := any(a).(interface {
				OnActorNameConflict(lv C, conflict bus.NameConflict)
			}); ok {
				h.OnActorNameConflict(lv, conflict)
			}
		}),
		params: []reflect.Type{reflect.TypeFor[bus.NameConflict]()},
		reply:  nil,
		mode:   DispatchCast,
	}
	start := func(lv any, self actorsys.PID) (DispatchFn, error) {
		c, ok := lv.(C)
		if !ok {
			return nil, contextError[C](name, lv)
		}
		a, err := factory()
		if err != nil {
			return nil, err
		}
		if a == nil {
			return nil, fmt.Errorf("actor spec %s: the factory returned a nil actor", name)
		}
		Bind(a, self)
		if starter, ok := any(a).(interface{ OnInit(lv C) error }); ok {
			if err := starter.OnInit(c); err != nil {
				return nil, fmt.Errorf("init: %w", err)
			}
		}
		receiver := reflect.ValueOf(a)
		return func(lv any, m actorsys.Message) (any, error) {
			if _, ok := lv.(C); !ok {
				return nil, contextError[C](name, lv)
			}
			h, ok := handlers[m.Name]
			if !ok {
				return nil, fmt.Errorf("actor spec %s: no handler %s: %w", name, m.Name, bus.ErrBadCall)
			}
			in, err := h.arguments(receiver, reflect.ValueOf(lv), m.Args)
			if err != nil {
				return nil, fmt.Errorf("actor spec %s: handler %s %w", name, m.Name, err)
			}
			return h.call(in)
		}, nil
	}
	return Spec{name: name, handlers: handlers, start: start}, nil
}

// SpecName returns the name of the spec of the actors of type T.
func SpecName[T HasActor]() string { return nameOf(reflect.TypeFor[T]()) }

// Name returns the name that addresses use for this spec.
func (s Spec) Name() string { return s.name }

// DispatchMode returns how a caller reaches the named handler.
func (s Spec) DispatchMode(method string) DispatchMode { return s.handlers[method].mode }

// Params returns the parameter types of the named handler, after the context.
func (s Spec) Params(method string) ([]reflect.Type, bool) {
	h, ok := s.handlers[method]
	return h.params, ok
}

// New creates an actor as the process self: the factory, then the actor's OnInit, if it has one.
// It returns the factory's error unchanged.
func (s Spec) New(lv any, self actorsys.PID) (DispatchFn, error) { return s.start(lv, self) }

// handler represents a method of an actor type that can be dispatched to.
type handler struct {
	fn     reflect.Value
	params []reflect.Type
	reply  reflect.Type // nil for a handler that returns only an error, or nothing
	mode   DispatchMode // DispatchCast for a handler without a result
}

var errorType = reflect.TypeFor[error]()

// arguments returns self, lv and args as the values that call takes.
// It returns ErrBadCall when args do not fit the handler's parameters.
func (h handler) arguments(self, lv reflect.Value, args []any) ([]reflect.Value, error) {
	if len(args) != len(h.params) {
		return nil, fmt.Errorf("takes %d arguments, not %d: %w", len(h.params), len(args), bus.ErrBadCall)
	}
	in := make([]reflect.Value, 0, len(args)+2)
	in = append(in, self, lv)
	for n, arg := range args {
		v := reflect.ValueOf(arg)
		switch {
		case !v.IsValid() && isNilable(h.params[n]):
			v = reflect.Zero(h.params[n]) // an untyped nil
		case !v.IsValid() || !v.Type().AssignableTo(h.params[n]):
			return nil, fmt.Errorf("takes a %v as argument %d, not a %T: %w", h.params[n], n+1, arg, bus.ErrBadCall)
		}
		in = append(in, v)
	}
	return in, nil
}

// isNilable reports whether nil is a value of the type.
func isNilable(t reflect.Type) bool {
	switch t.Kind() { //nolint:exhaustive // every other kind has no nil
	case reflect.Interface, reflect.Pointer, reflect.Map, reflect.Slice, reflect.Chan, reflect.Func:
		return true
	}
	return false
}

// call runs the handler on the values from arguments and returns its reply and its error.
func (h handler) call(in []reflect.Value) (any, error) {
	out := h.fn.Call(in)
	if h.mode == DispatchCast {
		return nil, nil
	}
	err, _ := out[len(out)-1].Interface().(error)
	if h.reply == nil {
		return nil, err
	}
	return out[0].Interface(), err
}

func contextError[C any](spec string, lv any) error {
	return fmt.Errorf("actor spec %s: the context is a %T, not a %v", spec, lv, reflect.TypeFor[C]())
}

// handlerOf reads m, a method that takes the handlers' context first.
func handlerOf(m reflect.Method) (handler, error) {
	t := m.Type
	if t.IsVariadic() {
		return handler{}, errors.New("a handler has no variadic parameter")
	}
	h := handler{fn: m.Func, params: nil, reply: nil, mode: DispatchCall}
	for i := 2; i < t.NumIn(); i++ {
		h.params = append(h.params, t.In(i))
	}
	switch {
	case t.NumOut() == 0:
		h.mode = DispatchCast
	case t.NumOut() == 1 && t.Out(0) == errorType:
	case t.NumOut() == 2 && t.Out(1) == errorType:
		h.reply = t.Out(0)
	default:
		return handler{}, errors.New("a handler returns (R, error), error or nothing")
	}
	return h, nil
}

// nameOf returns the spec name of an actor type.
func nameOf(actor reflect.Type) string { return actor.PkgPath() + "." + actor.Name() }
