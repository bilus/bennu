// Code generated from BOOK.org by make tangle. DO NOT EDIT.

// Package interpreter encapsulates the generic behaviour of a processes behind
// a live page connection.
package interpreter

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"reflect"
	"time"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/pkg/bus"
)

// View defines the callbacks shared by a view's processes.
// Mount creates each process's state, and Render builds its tree.
// HandleClientEvent and HandleServerEvent return the state to render
// after handling a browser event or a server event, respectively.
type View interface {
	Mount(lv livectx.Ctx) (any, error)
	Render(lv livectx.Ctx, state any) (*tree.Tree, error)
	HandleClientEvent(lv livectx.Ctx, state any, e event.ClientEvent) (any, error)
	HandleServerEvent(lv livectx.Ctx, state any, e event.ServerEvent) (any, error)
}

// Interpreter handles messages for one live view process. Calls to Handle
// must be serial; once the process ends, it ignores further messages.
type Interpreter struct {
	view View
	// ctx is the process's context. crash and Close cancel it, so a
	// handler can stop its I/O when the process ends. The first of them
	// sets the cause: errClosed for Close, the reported error for crash.
	ctx    context.Context
	cancel context.CancelCauseFunc
	// handlerTimeout limits one message's handler with its render; zero sets no limit.
	handlerTimeout time.Duration
	// name is the view's name from the join, for the log.
	name string
	// ctxHooks complete, in order, the context that a join builds.
	ctxHooks []func(livectx.Ctx) livectx.Ctx
	// lv is built at the join over ctx and reused by every event.
	lv    livectx.Ctx
	state any
	tree  *tree.Tree
	// self is the PID from the join, for the ids of events.
	self actorsys.PID
	// events is the number of the newest event.
	events uint64
}

// Option changes an [Interpreter] that New creates.
type Option func(*Interpreter)

// WithCtxHook passes the context of the view's join through hook before the mount.
// Several hooks run in the order of their options.
func WithCtxHook(hook func(livectx.Ctx) livectx.Ctx) Option {
	return func(s *Interpreter) { s.ctxHooks = append(s.ctxHooks, hook) }
}

// WithHandlerTimeout ends the process once a handler has run for d; zero sets no limit.
// It cancels the handler's context, and the process ends after the handler returns.
func WithHandlerTimeout(d time.Duration) Option {
	return func(s *Interpreter) { s.handlerTimeout = d }
}

// New creates an [Interpreter] for v.
func New(v View, opts ...Option) *Interpreter {
	ctx, cancel := context.WithCancelCause(context.Background())
	s := &Interpreter{view: v, ctx: ctx, cancel: cancel}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// HandlerParams returns the parameter types of the named method of the view's state.
// It returns false for a view that names no state type, and for a state without the method.
func (s *Interpreter) HandlerParams(method string) ([]reflect.Type, bool) {
	v, ok := s.view.(interface {
		HandlerParams(method string) ([]reflect.Type, bool)
	})
	if !ok {
		return nil, false
	}
	return v.HandlerParams(method)
}

// Handle processes m and returns its effects, along with a flag indicating
// whether the process has ended.
func (s *Interpreter) Handle(m event.Event) (effects []effect.Effect, ended bool) {
	if s.dead() {
		return nil, true
	}
	defer func() {
		if r := recover(); r != nil {
			effects, ended = s.withWarnings(s.crash(PhaseMessage, m, effect.NewPanicked(r))), true
		}
	}()
	switch m := m.(type) {
	case event.Join:
		return s.withWarnings(s.join(m)), s.dead()
	case event.ClientEvent:
		return s.withWarnings(s.handle(PhaseClientEvent, m, func(state any) (any, error) {
			return s.view.HandleClientEvent(s.lv, state, m)
		})), s.dead()
	case event.ServerEvent:
		return s.withWarnings(s.handle(PhaseServerEvent, m, func(state any) (any, error) {
			return s.view.HandleServerEvent(s.lv, state, m)
		})), s.dead()
	case event.Failure:
		return s.withWarnings(s.crash(m.Phase, m, m.Err)), true
	default:
		log.Printf("interpreter: unknown message %T", m)
		return nil, false
	}
}

// join mounts the connected view and returns its rendered tree.
func (s *Interpreter) join(j event.Join) []effect.Effect {
	s.name = j.View
	var effects []effect.Effect
	err := s.guardWithTimeout(j, func() error {
		u, err := url.Parse(j.URL)
		if err != nil {
			return fmt.Errorf("token url %q: %w", j.URL, err)
		}
		if err := checkClientURL(u, j.ClientURL); err != nil {
			return err
		}
		s.self = j.Self
		s.lv = livectx.WithCause(s.newCtx(j, u), s.nextCause(j))
		state, err := start(s.view, s.lv, j.Self)
		if err != nil {
			return err
		}
		s.state = state
		t, err := render(s.view, s.lv, state)
		if err != nil {
			return err
		}
		s.tree = t
		effects = append(effects, effect.NewRender(t))
		return nil
	})
	if err != nil {
		return s.crash(PhaseJoin, j, err)
	}
	return effects
}

// checkClientURL compares the URL the client joined with against the
// token's. The token's is signed and the client's is not, so the two must
// agree before anything runs.
func checkClientURL(token *url.URL, client string) error {
	c, err := url.Parse(client)
	if err != nil {
		return fmt.Errorf("join url %q: %w", client, err)
	}
	if c.RequestURI() != token.RequestURI() {
		return fmt.Errorf("join url %q does not match the token's %q", c.RequestURI(), token.RequestURI())
	}
	return nil
}

// Crash phases identify the operation that failed.
const (
	PhaseJoin        = "join"
	PhaseClientEvent = "client event"
	PhaseServerEvent = "server event"
	PhaseDeadRender  = "dead render"
	PhaseMessage     = "message"  // panic outside a guarded handler
	PhaseInternal    = "internal" // library panic outside the view's code
)

// crash logs the error and any panic stack, cancels the process context,
// and returns a Crash effect containing the report. It returns nil without
// logging when err is context.Canceled and Close set the cause.
func (s *Interpreter) crash(during string, m event.Event, err error) []effect.Effect {
	if errors.Is(err, context.Canceled) && errors.Is(context.Cause(s.ctx), errClosed) {
		return nil
	}
	log.Printf("interpreter: %s crashed the process: %v%s", during, err, effect.StackText(err))
	s.cancel(err)
	return []effect.Effect{effect.NewCrash(newCrashReport(during, m, err, s.state))}
}

// guardWithTimeout calls f, the handling of m, under guard and the handler timeout.
// After the timeout it cancels the process's context and returns an error, whatever f returns.
func (s *Interpreter) guardWithTimeout(m event.Event, f func() error) error {
	if s.handlerTimeout <= 0 {
		return guard(f)
	}
	timeoutErr := fmt.Errorf("%s of view %q ran longer than %v", handlerName(m), s.name, s.handlerTimeout)
	timer := time.AfterFunc(s.handlerTimeout, func() {
		log.Printf("interpreter: %v, so its context is canceled", timeoutErr)
		s.cancel(timeoutErr)
	})
	err := guard(f)
	if timer.Stop() {
		return err
	}
	if err == nil {
		return timeoutErr
	}
	return fmt.Errorf("%w: %w", timeoutErr, err)
}

// handlerName names what runs for m, for the log.
func handlerName(m event.Event) string {
	switch m := m.(type) {
	case event.Join:
		return "the join"
	case event.ClientEvent:
		return m.Method.String()
	case event.ServerEvent:
		if sent, ok := m.Payload.(actorsys.Message); ok {
			return sent.Name
		}
		return fmt.Sprintf("the handler of %T", m.Payload)
	default:
		return fmt.Sprintf("the handler of %T", m)
	}
}

// guard calls f and turns a recovered panic into an error with a stack.
func guard(f func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = effect.NewPanicked(r)
		}
	}()
	return f()
}

// Close ends the process from any goroutine: its context is cancelled, so
// a running handler can stop its I/O, and every later message is ignored.
// A handler or render that then returns context.Canceled reports no crash.
// Closing twice is harmless.
func (s *Interpreter) Close() { s.cancel(errClosed) }

// errClosed marks a cancellation by Close.
var errClosed = errors.New("interpreter: the process was closed")

// dead reports whether the process has ended, by a crash or by Close.
func (s *Interpreter) dead() bool { return s.ctx.Err() != nil }

// handle runs an event handler and renders its returned state.
// It compares the new tree with the previous tree and returns a Morph
// effect. A handler or render error, including a recovered panic,
// ends the process with a crash report for the given phase.
func (s *Interpreter) handle(during string, m event.Event, handler func(state any) (any, error)) []effect.Effect {
	var effects []effect.Effect
	s.lv = livectx.WithCause(s.lv, s.nextCause(m))
	err := s.guardWithTimeout(m, func() error {
		state, err := handler(s.state)
		if err != nil {
			return err
		}
		s.state = state
		next, err := render(s.view, s.lv, state)
		if err != nil {
			return err
		}
		change, _ := tree.Compare(s.tree, next)
		s.tree = next
		effects = append(effects, effect.NewMorph(change))
		return nil
	})
	if err != nil {
		return s.crash(during, m, err)
	}
	return effects
}

// nextCause numbers the event m and returns the cause for the messages of its handler.
func (s *Interpreter) nextCause(m event.Event) bus.Cause {
	s.events++
	var cause bus.Cause
	if e, ok := m.(event.ServerEvent); ok {
		if sent, ok := e.Payload.(actorsys.Message); ok {
			cause = sent.Cause
		}
	}
	return cause.Next(bus.EventID{Process: s.self, Number: s.events})
}

// render clears targets, calls v.Render and prefixes its errors with "render:".
// It rejects a nil tree with an error naming the state's type before any tree visitor dereferences it.
func render(v View, lv livectx.Ctx, state any) (*tree.Tree, error) {
	livectx.ResetRender(lv)
	t, err := v.Render(lv, state)
	if err == nil {
		err = livectx.RenderError(lv)
	}
	if err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}
	if t == nil {
		return nil, fmt.Errorf("render: Render returned a nil tree with no error, for state %T", state)
	}
	return t, nil
}

// newCtx returns the context of a joined view, after every hook.
// NOTE: It is the interpreter's one call of livectx.New, so no context skips the hooks.
func (s *Interpreter) newCtx(j event.Join, u *url.URL) livectx.Ctx {
	lv := livectx.New(s.ctx, j.View, u, j.Session, true)
	for _, hook := range s.ctxHooks {
		lv = hook(lv)
	}
	return lv
}

// start mounts the view's state, binds it to the process self and runs its Init method, if it has one.
// A failed Init returns the mounted state too, for the crash report.
func start(v View, lv livectx.Ctx, self actorsys.PID) (any, error) {
	state, err := v.Mount(lv)
	if err != nil {
		return nil, err
	}
	actor.Bind(state, self)
	if s, ok := state.(interface{ Init(lv livectx.Ctx) error }); ok {
		if err := s.Init(lv); err != nil {
			return state, fmt.Errorf("init: %w", err)
		}
	}
	return state, nil
}
