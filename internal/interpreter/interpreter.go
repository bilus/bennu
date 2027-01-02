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
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/pkg/bus"
)

// View defines the callbacks shared by a view's processes.
// New creates each process's state, and Render builds its tree.
// HandleClientEvent and HandleActorMessage return the state to render
// after handling a browser event or an actor message, respectively.
type View interface {
	New() (any, error)
	Render(lv livectx.Ctx, state any) (*tree.Tree, error)
	HandleClientEvent(lv livectx.Ctx, state any, e event.ClientEvent) (any, error)
	HandleActorMessage(lv livectx.Ctx, state any, e event.ActorMessage) (any, error)
}

// Mounter is a view's state with an OnMount, which runs at each start of the view.
type Mounter interface {
	OnMount(lv livectx.Ctx, p livectx.Params) error
}

// ParamsReader is a view's state with an OnParams, which runs after each start and at each patch of the page's URL.
type ParamsReader interface {
	OnParams(lv livectx.Ctx, p livectx.Params) error
}

// Unmounter is a view's state with an OnUnmount, which runs once after the end of a view that started.
type Unmounter interface {
	OnUnmount(lv livectx.Ctx)
}

// IsCallback reports whether bennu itself calls a state's method of the name, so the method is no handler.
func IsCallback(method string) bool {
	_, onMount := reflect.TypeFor[Mounter]().MethodByName(method)
	_, onParams := reflect.TypeFor[ParamsReader]().MethodByName(method)
	_, onUnmount := reflect.TypeFor[Unmounter]().MethodByName(method)
	return onMount || onParams || onUnmount || actor.IsCallback(method)
}

var (
	errMountSignature   = errors.New("method OnMount: its signature must be OnMount(lv bennu.Ctx, p bennu.Params) error")
	errParamsSignature  = errors.New("method OnParams: its signature must be OnParams(lv bennu.Ctx, p bennu.Params) error")
	errUnmountSignature = errors.New("method OnUnmount: its signature must be OnUnmount(lv bennu.Ctx)")
)

// ValidateStateType returns an error for a state type whose OnInit, OnMount, OnParams or OnUnmount has a wrong signature.
func ValidateStateType(state reflect.Type) error {
	_, onMount := state.MethodByName("OnMount")
	_, onParams := state.MethodByName("OnParams")
	_, onUnmount := state.MethodByName("OnUnmount")
	err := actor.ValidateType(state)
	switch {
	case err != nil:
	case onMount && !state.Implements(reflect.TypeFor[Mounter]()):
		err = errMountSignature
	case onParams && !state.Implements(reflect.TypeFor[ParamsReader]()):
		err = errParamsSignature
	case onUnmount && !state.Implements(reflect.TypeFor[Unmounter]()):
		err = errUnmountSignature
	}
	if err != nil {
		return fmt.Errorf("view state %v: %w", state, err)
	}
	return nil
}

// Interpreter handles messages for one live view process. Calls to Handle
// must be serial; once the process ends, it ignores further messages.
type Interpreter struct {
	view View
	// ctx is the process's context. crash and Cancel cancel it, so a
	// handler can stop its I/O when the process ends. The first of them
	// sets the cause: errCanceled for Cancel, the reported error for crash.
	ctx    context.Context
	cancel context.CancelCauseFunc
	// handlerTimeout limits one message's handler with its render; zero sets no limit.
	handlerTimeout time.Duration
	// name is the view's name from the join, for the log.
	name string
	// ctxHooks complete, in order, the context that a join builds.
	ctxHooks []func(livectx.Ctx) livectx.Ctx
	// lv is built at the join over ctx and reused by every event.
	lv livectx.Ctx
	// params holds the request's data from the join.
	params livectx.Params //exhaustruct:optional
	state  any
	// mounted is true from a successful OnMount, or a start without one, until Close.
	mounted bool //exhaustruct:optional
	tree    *tree.Tree
	// self is the PID from the join, for the ids of events.
	self actorsys.PID
	// events is the number of the newest event.
	events uint64
	// record is nil without an event log.
	record eventlog.Recorder //exhaustruct:optional
}

// Option changes an [Interpreter] that New creates.
type Option func(*Interpreter)

// WithCtxHook passes the context of the view's join through hook before the view starts.
// Several hooks run in the order of their options.
func WithCtxHook(hook func(livectx.Ctx) livectx.Ctx) Option {
	return func(s *Interpreter) { s.ctxHooks = append(s.ctxHooks, hook) }
}

// WithHandlerTimeout ends the process once a handler has run for d; zero sets no limit.
// It cancels the handler's context, and the process ends after the handler returns.
func WithHandlerTimeout(d time.Duration) Option {
	return func(s *Interpreter) { s.handlerTimeout = d }
}

// WithEventLog passes record an entry for each join, client event and actor message.
// An event that Cancel interrupts gets no entry.
func WithEventLog(record eventlog.Recorder) Option {
	return func(s *Interpreter) { s.record = record }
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
	case event.Patch:
		return s.withWarnings(s.patch(m)), s.dead()
	case event.ActorMessage:
		return s.withWarnings(s.handle(PhaseActorMessage, m, func(state any) (any, error) {
			return s.view.HandleActorMessage(s.lv, state, m)
		})), s.dead()
	case event.Failure:
		return s.withWarnings(s.crash(m.Phase, m, m.Err)), true
	default:
		log.Printf("interpreter: unknown message %T", m)
		return nil, false
	}
}

// join starts the connected view and returns its rendered tree.
func (s *Interpreter) join(j event.Join) []effect.Effect {
	s.name = j.View
	s.self = j.Self
	id, cause := s.nextEvent(j)
	took := timing{eventStart: time.Now(), handler: 0, render: 0}
	var effects []effect.Effect
	err := s.guardWithTimeout(j, func() error {
		u, err := url.Parse(j.URL)
		if err != nil {
			return fmt.Errorf("token url %q: %w", j.URL, err)
		}
		if err := checkClientURL(u, j.ClientURL); err != nil {
			return err
		}
		s.lv = livectx.WithCause(s.newCtx(), cause.Next(id))
		if err := timed(&took.handler, func() error {
			s.params = livectx.NewParams(j.View, u, j.Session)
			state, err := start(s.view, s.lv, s.params, j.Self)
			if err != nil {
				return err
			}
			s.state, s.mounted = state, true
			return passParams(state, s.lv, s.params)
		}); err != nil {
			return err
		}
		var t *tree.Tree
		if err := timed(&took.render, func() (err error) {
			t, err = render(s.view, s.lv, s.state)
			return err
		}); err != nil {
			return err
		}
		s.tree = t
		effects = append(effects, effect.NewRender(t))
		return nil
	})
	s.recordEvent(id, cause, j, "", took, err)
	if err != nil {
		return s.crash(PhaseJoin, j, err)
	}
	return effects
}

// patch runs OnParams with the patch's query and renders the view.
// For another path it starts nothing and redirects the browser to the URL.
func (s *Interpreter) patch(p event.Patch) []effect.Effect {
	// NOTE: HTTP middleware has checked the page's own path alone, so another one needs a new request.
	// Phoenix patches to any route of the same view.
	if p.URL.EscapedPath() != s.params.URL.EscapedPath() {
		return []effect.Effect{effect.NewRedirect(p.URL.String())}
	}
	return s.handle(PhasePatch, p, func(state any) (any, error) {
		if _, ok := state.(ParamsReader); !ok {
			return state, fmt.Errorf("view state %T has no method OnParams(lv bennu.Ctx, p bennu.Params) error, which a patch link needs", state)
		}
		u := *s.params.URL
		u.RawQuery = p.URL.RawQuery
		params := s.params
		params.URL = &u
		return state, passParams(state, s.lv, params)
	})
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
	PhaseJoin         = "join"
	PhaseClientEvent  = "client event"
	PhasePatch        = "patch"
	PhaseActorMessage = "actor message"
	PhaseDeadRender   = "dead render"
	PhaseMessage      = "message"  // panic outside a guarded handler
	PhaseInternal     = "internal" // library panic outside the view's code
)

// crash logs the error and any panic stack, cancels the process context,
// and returns a Crash effect containing the report. It returns nil without
// logging when err is context.Canceled and Cancel set the cause.
func (s *Interpreter) crash(during string, m event.Event, err error) []effect.Effect {
	if s.stoppedByCancel(err) {
		return nil
	}
	log.Printf("interpreter: %s crashed the process: %v%s", during, err, effect.StackText(err))
	s.cancel(err)
	return []effect.Effect{effect.NewCrash(newCrashReport(during, m, err, s.state))}
}

// stoppedByCancel reports whether err comes from the cancellation by Cancel.
func (s *Interpreter) stoppedByCancel(err error) bool {
	return errors.Is(err, context.Canceled) && errors.Is(context.Cause(s.ctx), errCanceled)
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
	case event.Patch:
		return "OnParams"
	case event.ActorMessage:
		return m.Message.Name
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

// Cancel ends the process from any goroutine: its context is cancelled, so
// a running handler can stop its I/O, and every later message is ignored.
// A handler or render that then returns context.Canceled reports no crash.
// A second call changes nothing.
// NOTE: It runs no OnUnmount, since a handler can still use the state.
func (s *Interpreter) Cancel() { s.cancel(errCanceled) }

// Close ends the process as Cancel does, and runs the OnUnmount of a state whose OnMount succeeded.
// A second call runs nothing. Like Handle, it must not run beside another call of Handle or Close.
func (s *Interpreter) Close() {
	s.Cancel()
	if s.mounted {
		s.mounted = false
		unmount(s.lv, s.state)
	}
}

// errCanceled marks a cancellation by Cancel.
var errCanceled = errors.New("interpreter: the process was canceled")

// dead reports whether the process has ended, by a crash or by Cancel.
func (s *Interpreter) dead() bool { return s.ctx.Err() != nil }

// handle runs an event handler and renders its returned state.
// It compares the new tree with the previous tree and returns a Morph
// effect. A handler or render error, including a recovered panic,
// ends the process with a crash report for the given phase.
func (s *Interpreter) handle(during string, m event.Event, handler func(state any) (any, error)) []effect.Effect {
	var effects []effect.Effect
	id, cause := s.nextEvent(m)
	took := timing{eventStart: time.Now(), handler: 0, render: 0}
	s.lv = livectx.WithCause(s.lv, cause.Next(id))
	// NOTE: Before the handler, since a caller can change its arguments once it has the reply.
	callArgs := s.formatCallArgs(m)
	err := s.guardWithTimeout(m, func() error {
		if err := timed(&took.handler, func() error {
			state, err := handler(s.state)
			if err == nil {
				s.state = state
			}
			return err
		}); err != nil {
			return err
		}
		var next *tree.Tree
		if err := timed(&took.render, func() (err error) {
			next, err = render(s.view, s.lv, s.state)
			return err
		}); err != nil {
			return err
		}
		change, _ := tree.Compare(s.tree, next)
		s.tree = next
		effects = append(effects, effect.NewMorph(change))
		return nil
	})
	s.recordEvent(id, cause, m, callArgs, took, err)
	if err != nil {
		return s.crash(during, m, err)
	}
	return effects
}

// nextEvent numbers the event m and returns its id and its cause.
func (s *Interpreter) nextEvent(m event.Event) (bus.EventID, bus.Cause) {
	s.events++
	id := bus.EventID{Process: s.self, Number: s.events}
	if e, ok := m.(event.ActorMessage); ok {
		return id, e.Message.Cause
	}
	return id, bus.Cause{}
}

// formatCallArgs returns the arguments of a call as text, or "" for another event and without an event log.
func (s *Interpreter) formatCallArgs(m event.Event) string {
	e, ok := m.(event.ActorMessage)
	if !ok || s.record == nil || !e.Message.ExpectsReply() {
		return ""
	}
	return eventlog.FormatArgs(e.Message.Args)
}

// newEventLogEntry describes the event m with its durations and its error.
func (s *Interpreter) newEventLogEntry(id bus.EventID, cause bus.Cause, m event.Event, callArgs string, took timing, err error) eventlog.Loggable {
	entry := eventlog.Entry{
		ID:             id,
		Cause:          cause,
		Start:          took.eventStart,
		Process:        s.name,
		Name:           "",
		Duration:       took.handler,
		RenderDuration: took.render,
		Err:            eventlog.FormatError(err),
	}
	switch m := m.(type) {
	case event.ClientEvent:
		entry.Name = m.Method.String()
		return eventlog.ClientEventEntry{Entry: entry, ValueAttrs: eventlog.ClientValues(m)}
	case event.Patch:
		entry.Name = eventlog.FormatURL(m.URL)
		return eventlog.PatchEntry{Entry: entry}
	case event.ActorMessage:
		entry.Name = m.Message.Name
		if m.Message.ExpectsReply() {
			return eventlog.CallEntry{Entry: entry, Args: callArgs}
		}
		return eventlog.CastEntry{Entry: entry, Args: eventlog.FormatArgs(m.Message.Args)}
	}
	// NOTE: Only the join is left, since a Failure gets no entry.
	if join, ok := m.(event.Join); ok {
		if u, err := url.Parse(join.URL); err == nil {
			entry.Name = u.Path
		}
	}
	return eventlog.JoinEntry{Entry: entry}
}

// timing holds the start of an event and the durations of its handler and render.
// A skipped handler or render has the duration zero.
type timing struct {
	eventStart      time.Time
	handler, render time.Duration
}

// recordEvent passes the recorder err and a function that builds the entry of m.
func (s *Interpreter) recordEvent(id bus.EventID, cause bus.Cause, m event.Event, callArgs string, took timing, err error) {
	if s.record == nil || s.stoppedByCancel(err) {
		return
	}
	s.record(err, func() eventlog.Loggable { return s.newEventLogEntry(id, cause, m, callArgs, took, err) })
}

// timed runs f and sets d to its duration, also when f panics.
func timed(d *time.Duration, f func() error) error {
	start := time.Now()
	defer func() { *d = time.Since(start) }()
	return f()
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
func (s *Interpreter) newCtx() livectx.Ctx {
	lv := livectx.New(s.ctx, true)
	for _, hook := range s.ctxHooks {
		lv = hook(lv)
	}
	return lv
}

// start creates the view's state and binds it to the process self.
// It then runs the OnInit of a state with an Actor, and the OnMount of a state that has one.
// An error of either returns the state too, for the crash report.
func start(v View, lv livectx.Ctx, p livectx.Params, self actorsys.PID) (any, error) {
	state, err := v.New()
	if err != nil {
		return nil, err
	}
	actor.Bind(state, self)
	if a, ok := state.(interface {
		actor.HasActor
		OnInit(lv livectx.Ctx) error
	}); ok {
		if err := a.OnInit(lv); err != nil {
			return state, fmt.Errorf("init: %w", err)
		}
	}
	if m, ok := state.(Mounter); ok {
		if err := m.OnMount(lv, p); err != nil {
			return state, fmt.Errorf("mount: %w", err)
		}
	}
	return state, nil
}

// passParams runs the OnParams of a state that has one.
func passParams(state any, lv livectx.Ctx, p livectx.Params) error {
	r, ok := state.(ParamsReader)
	if !ok {
		return nil
	}
	if err := r.OnParams(lv, p); err != nil {
		return fmt.Errorf("params: %w", err)
	}
	return nil
}

// unmountTimeout limits the context of an OnUnmount.
const unmountTimeout = 5 * time.Second

// unmount runs the OnUnmount of a state that has one, and logs its panic.
// NOTE: The view's own context has ended by now, so OnUnmount gets a new one.
func unmount(lv livectx.Ctx, state any) {
	u, ok := state.(Unmounter)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(lv.Context), unmountTimeout)
	defer cancel()
	if err := guard(func() error {
		u.OnUnmount(lv.WithContext(ctx))
		return nil
	}); err != nil {
		log.Printf("interpreter: OnUnmount of %T: %v%s", state, err, effect.StackText(err))
	}
}
