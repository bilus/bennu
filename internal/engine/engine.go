// Code generated from BOOK.org by make tangle. DO NOT EDIT.

// Package engine runs registered views over client connections and
// signs and verifies their tokens.
package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"maps"
	"sync"
	"time"

	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/internal/token"
	"github.com/bilus/bennu/pkg/bus"
)

// Engine serves live pages: it runs a registered view for each page that a
// client joins over its connection.
type Engine struct {
	signer    token.Signer
	actors    *native.ActorSystem
	mu        sync.Mutex
	views     map[string]interpreter.View
	devtools  string        // devtools' view name, or "" without development mode
	stopped   chan struct{} // closed by killViews
	killViews func()        // makes every Serve return; later calls do nothing
	// conns holds each open connection with a channel that closes at its end.
	conns map[*viewConn]chan struct{}

	handlerTimeout time.Duration     // limits each handler of a view; zero sets no limit
	recordPage     eventlog.Recorder // records the events of the pages; nil without a destination
}

// EventSinks selects the destinations for the events of pages and actors.
type EventSinks struct {
	// Log writes each event; nil writes none.
	Log *slog.Logger
	// Devtools sends a page's events, and those of the actors in its chain, to the page's devtools.
	Devtools bool
	// GlobalViewDebugEvents sends the debug events of views over the bus too, also without Devtools.
	GlobalViewDebugEvents bool
}

// recorder returns a recorder that sends each event to the selected destinations, or nil without any.
// The function page selects the PID that names the topic of the event.
func (sinks EventSinks) recorder(actors func() *native.ActorSystem, page func(eventlog.Entry) bus.PID) eventlog.Recorder {
	debugs := sinks.Devtools || sinks.GlobalViewDebugEvents
	if sinks.Log == nil && !debugs {
		return nil
	}
	return func(err error, build func() eventlog.Loggable) {
		logs := sinks.Log != nil && eventlog.ShouldLog(sinks.Log, err)
		if !logs && !debugs {
			return
		}
		entry := build()
		if logs {
			entry.Log(sinks.Log)
		}
		if debugs {
			sendToDevtools(actors(), page(entry.Common()), entry)
		}
	}
}

// sendToDevtools sends the entry to the page's devtools, unless the PID is zero.
func sendToDevtools(actors *native.ActorSystem, page bus.PID, entry eventlog.Loggable) {
	if page.IsZero() {
		return
	}
	if err := actors.BroadcastViewDebugEvent(page, eventlog.NewViewDebugMessage(entry)); err != nil {
		log.Printf("engine: %v", err)
	}
}

// New creates an empty view registry whose tokens secret signs and maxAge expires.
// Its topics also reach the other processes on the bus.
// A view ends once one of its handlers has run for handlerTimeout; zero sets no limit.
// The events of the actors, and of every view except devtools, go to the destinations in events.
func New(secret []byte, maxAge time.Duration, on bus.Bus, names bus.Registry, handlerTimeout time.Duration, events EventSinks) (*Engine, error) {
	var actors *native.ActorSystem
	system := func() *native.ActorSystem { return actors }
	// An actor's event goes to the topic of the process that handled its origin.
	recordActor := events.recorder(system, func(e eventlog.Entry) bus.PID { return e.Cause.Origin.Process })
	recordPage := events.recorder(system, func(e eventlog.Entry) bus.PID { return e.ID.Process })
	var opts []native.Option
	if recordActor != nil {
		opts = append(opts, native.WithEventLog(recordActor))
	}
	if events.GlobalViewDebugEvents {
		opts = append(opts, native.WithGlobalViewDebugEvents())
	}
	actors, err := native.NewActorSystemWith(on, names, opts...)
	if err != nil {
		return nil, fmt.Errorf("engine: %w", err)
	}
	stopped := make(chan struct{})
	return &Engine{
		signer:         token.Signer{Secret: secret, MaxAge: maxAge},
		actors:         actors,
		views:          map[string]interpreter.View{},
		conns:          map[*viewConn]chan struct{}{},
		stopped:        stopped,
		killViews:      sync.OnceFunc(func() { close(stopped) }),
		handlerTimeout: handlerTimeout,
		recordPage:     recordPage,
	}, nil
}

// Stop makes every Serve return, which ends its views, and then ends the actors.
// It waits 5 seconds at most for the views, and then as long for the actors.
// Its error names each view and actor that still runs.
func (e *Engine) Stop() error {
	e.killViews()
	// NOTE: The actors end after the views, whose OnUnmount can call them.
	if err := errors.Join(e.waitForConnsToClose(), e.actors.Stop()); err != nil {
		return fmt.Errorf("engine: %w", err)
	}
	return nil
}

// viewConn is a connection whose replies are encoded frames.
type viewConn = native.Conn[[][]byte]

// connStopTimeout bounds the wait of Stop for the connections.
const connStopTimeout = 5 * time.Second

// openConn creates a connection that Stop waits for. It returns false once the engine is stopped.
func (e *Engine) openConn() (*viewConn, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	select {
	case <-e.stopped:
		return nil, false
	default:
	}
	c := native.NewConn(e.actors, e.encodeReply)
	e.conns[c] = make(chan struct{})
	return c, true
}

// closeConn closes the connection, waits for the end of its views and removes it.
func (e *Engine) closeConn(c *viewConn) {
	c.Close()
	e.mu.Lock()
	defer e.mu.Unlock()
	close(e.conns[c])
	delete(e.conns, c)
}

// waitForConnsToClose waits connStopTimeout at most for the connections' ends, and returns an error for each view that still runs.
func (e *Engine) waitForConnsToClose() error {
	e.mu.Lock()
	open := maps.Clone(e.conns)
	e.mu.Unlock()
	timeout := time.After(connStopTimeout)
	for _, closed := range open {
		select {
		case <-closed:
		case <-timeout:
			return errRunningViews(open)
		}
	}
	return nil
}

// errRunningViews returns an error that names the running views of the connections, or nil without any.
func errRunningViews(conns map[*viewConn]chan struct{}) error {
	var errs []error
	for c := range conns {
		for _, name := range c.RunningViews() {
			errs = append(errs, fmt.Errorf("view %q still runs", name))
		}
	}
	return errors.Join(errs...)
}

// RegisterView registers v under name for later joins. It panics if name
// is empty or already registered, so each view needs a distinct, nonempty
// name within the engine.
func (e *Engine) RegisterView(name string, v interpreter.View) {
	if name == "" {
		panic("engine: a view's name must not be empty")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, taken := e.views[name]; taken {
		panic(fmt.Sprintf("engine: view %q registered twice", name))
	}
	e.views[name] = v
}

// Ctx returns a context outside any view, whose calls reach the engine's actors.
func (e *Engine) Ctx(ctx context.Context) livectx.Ctx {
	return e.withActors(livectx.New(ctx, false))
}

// withActors returns lv with the engine's actor system.
func (e *Engine) withActors(lv livectx.Ctx) livectx.Ctx { return livectx.WithActors(lv, e.actors) }

// BootView creates an interpreter for a registered view.
// It returns an error if name is absent from the registry.
func (e *Engine) BootView(name string) (*interpreter.Interpreter, error) {
	e.mu.Lock()
	v, ok := e.views[name]
	isDevtools := name == e.devtools
	e.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("unknown view %q", name)
	}
	opts := []interpreter.Option{interpreter.WithCtxHook(e.withActors), interpreter.WithHandlerTimeout(e.handlerTimeout)}
	if !isDevtools && e.recordPage != nil {
		opts = append(opts, interpreter.WithEventLog(e.recordPage))
	}
	return interpreter.New(v, opts...), nil
}

// viewID derives a stable DOM ID from name. The container and the
// engine use the same ID for the client's channel topic.
func viewID(name string) string {
	sum := sha256.Sum256([]byte(name))
	return "phx-" + hex.EncodeToString(sum[:4])
}

// topicOf returns the channel topic of the named view.
func topicOf(name string) string { return "lv:" + viewID(name) }

// RegisterDevTools registers v and records name as the devtools view.
// A later call replaces the recorded name; RegisterView still requires
// a nonempty name that has not already been registered.
func (e *Engine) RegisterDevTools(name string, v interpreter.View) {
	e.RegisterView(name, v)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.devtools = name
}

// debugSubscribers names the topics of the processes that get the view's debug events: devtools, if registered.
// Devtools itself has none.
func (e *Engine) debugSubscribers(name string) []string {
	devToolsTopic, devToolsEnabled := e.devtoolsTopic()
	if !devToolsEnabled || topicOf(name) == devToolsTopic {
		return nil
	}
	return []string{devToolsTopic}
}

// suppressCrash determines whether a crash on topic gets an ok reply instead of
// an error, i.e. in development mode, on every topic but devtools' own.
func (e *Engine) suppressCrash(topic string) bool {
	devToolsTopic, devToolsEnabled := e.devtoolsTopic()
	return devToolsEnabled && topic != devToolsTopic
}

// devtoolsTopic names the topic for devtools unless they are absent.
func (e *Engine) devtoolsTopic() (string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.devtools == "" {
		return "", false
	}
	return topicOf(e.devtools), true
}
