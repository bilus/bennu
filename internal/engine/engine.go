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
	"net/http"
	"sync"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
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
	signer token.Signer
	actors *native.ActorSystem //exhaustruct:optional // set by New
	mu     sync.Mutex
	views  map[string]interpreter.View
	routes *http.ServeMux // finds the view of a URL; holds each view except devtools
	// liveSessions holds the group of each view except devtools.
	liveSessions map[string]string
	devtools     string        // devtools' view name, or "" without development mode
	stopped      chan struct{} // closed by killViews
	killViews    func()        // makes every Serve return; later calls do nothing
	// conns holds each open connection with a channel that closes at its end.
	conns map[*viewConn]chan struct{}

	handlerTimeout time.Duration // limits each handler of a view; zero sets no limit
	events         EventSinks
	recordPage     eventlog.Recorder //exhaustruct:optional // records the events of the pages; nil without a destination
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

// viewDebugEventsEnabled reports whether views send debug events.
func (sinks EventSinks) viewDebugEventsEnabled() bool {
	return sinks.Devtools || sinks.GlobalViewDebugEvents
}

// recorder returns a recorder that sends each event to the selected destinations, or nil without any.
// The function page selects the PID that names the topic of the event.
func (sinks EventSinks) recorder(broadcastDebugEvent func(view bus.PID, m actorsys.Message), page func(eventlog.Entry) bus.PID) eventlog.Recorder {
	debugs := sinks.viewDebugEventsEnabled()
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
			broadcastDebugEvent(page(entry.Common()), eventlog.NewViewDebugMessage(entry))
		}
	}
}

// broadcastDebugEvent sends the message to the debug subscribers of the view.
// It sends nothing for a zero PID, or without a destination for debug events.
func (e *Engine) broadcastDebugEvent(view bus.PID, m actorsys.Message) {
	if view.IsZero() || !e.events.viewDebugEventsEnabled() {
		return
	}
	// NOTE: A crash report can hold raw form values and the page's state, so it stays on this node by default.
	broadcast := e.actors.BroadcastLocalOnly
	if e.events.GlobalViewDebugEvents {
		broadcast = e.actors.Broadcast
	}
	if err := broadcast(eventlog.NewViewDebugTopic(view).Address(), m); err != nil {
		log.Printf("engine: %s of view %v: %v", m.Name, view, err)
	}
}

// subscribeToDebugEvents makes the subscriber get the debug events of the view, and logs any error.
func (e *Engine) subscribeToDebugEvents(view, subscriber bus.PID) {
	topic := eventlog.NewViewDebugTopic(view)
	if err := e.actors.SubscribeLocalOnly(topic, subscriber); err != nil {
		log.Printf("engine: %v gets no debug events of view %v: %v", subscriber, view, err)
	}
	if !e.events.GlobalViewDebugEvents {
		return
	}
	// NOTE: A separate step, so the subscriber gets the messages of this node when the bus fails.
	// The topic holds each subscriber once, so no message arrives twice.
	if err := e.actors.Subscribe(topic, subscriber); err != nil {
		log.Printf("engine: %v gets no debug events of view %v from other nodes: %v", subscriber, view, err)
	}
}

// New creates an empty view registry whose tokens secret signs and maxAge expires.
// Its topics also reach the other processes on the bus.
// A view ends once one of its handlers has run for handlerTimeout; zero sets no limit.
// The events of the actors, and of every view except devtools, go to the destinations in events.
func New(secret []byte, maxAge time.Duration, on bus.Bus, names bus.Registry, handlerTimeout time.Duration, events EventSinks) (*Engine, error) {
	stopped := make(chan struct{})
	e := &Engine{
		signer:         token.Signer{Secret: secret, MaxAge: maxAge},
		views:          map[string]interpreter.View{},
		routes:         http.NewServeMux(),
		liveSessions:   map[string]string{},
		conns:          map[*viewConn]chan struct{}{},
		stopped:        stopped,
		killViews:      sync.OnceFunc(func() { close(stopped) }),
		handlerTimeout: handlerTimeout,
		events:         events,
	}
	e.recordPage = events.recorder(e.broadcastDebugEvent, func(entry eventlog.Entry) bus.PID { return entry.ID.Process })
	var opts []native.Option
	// An actor's event goes to the topic of the process that handled its origin.
	if record := events.recorder(e.broadcastDebugEvent, func(entry eventlog.Entry) bus.PID { return entry.Cause.Origin.Process }); record != nil {
		opts = append(opts, native.WithEventLog(record))
	}
	actors, err := native.NewActorSystemWith(on, names, opts...)
	if err != nil {
		return nil, fmt.Errorf("engine: %w", err)
	}
	e.actors = actors
	return e, nil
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
	c := native.NewConn(e.actors, e.encodeReply, e.broadcastDebugEvent, e.subscribeToDebugEvents)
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

// RegisterView registers v under name, its route pattern, for later joins.
// Views with the same liveSession can redirect to each other over the open connection.
// Like http.ServeMux, it panics if the pattern is invalid, already registered
// or in conflict with another one.
func (e *Engine) RegisterView(name string, v interpreter.View, liveSession string) {
	e.addView(name, v)
	e.routes.Handle("GET "+name, route(name))
	e.mu.Lock()
	defer e.mu.Unlock()
	e.liveSessions[name] = liveSession
}

// shareLiveSession reports whether the two views are in one group. Devtools is in none.
func (e *Engine) shareLiveSession(name, other string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	a, ok := e.liveSessions[name]
	b, otherOK := e.liveSessions[other]
	return ok && otherOK && a == b
}

// route is a view's name as an http.Handler, so findRoute can read it from Engine.routes.
type route string

// ServeHTTP answers 404. Engine.routes only finds routes and serves no request.
func (route) ServeHTTP(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }

// findRoute returns the name of the view at the URL, or "" without one.
// It returns "" for a URL that http.ServeMux would redirect, such as /teams/../admin.
func (e *Engine) findRoute(pageURL string) string {
	r, err := http.NewRequestWithContext(context.Background(), http.MethodGet, pageURL, nil)
	if err != nil {
		return ""
	}
	h, _ := e.routes.Handler(r)
	name, _ := h.(route)
	return string(name)
}

// addView records v under name. It panics if name is empty or taken.
func (e *Engine) addView(name string, v interpreter.View) {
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

// RegisterDevTools registers v and records name as the devtools view, which
// has no route. A later call replaces the recorded name. It panics if name is
// empty or already registered.
func (e *Engine) RegisterDevTools(name string, v interpreter.View) {
	e.addView(name, v)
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
