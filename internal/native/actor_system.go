package native //nolint:revive // native.go holds the package comment

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/mailbox"
	"github.com/bilus/bennu/internal/safe"
	"github.com/bilus/bennu/pkg/bus"
)

// ActorSystem is an implementation of an actor system using goroutines.
type ActorSystem struct {
	mu sync.Mutex //exhaustruct:optional
	// processes holds what runs under each PID: a view or an actor.
	processes map[actorsys.PID]actorsys.Process
	// node names this system in the PIDs of its processes.
	node   string
	lastID uint64 //exhaustruct:optional the ID of the newest PID
	// topics holds the processes that subscribed; no entry for a topic without subscribers.
	// NOTE: unregister drops a PID, so each PID here has an entry in processes.
	topics map[actorsys.TopicAddress]map[actorsys.PID]struct{}
	// bus reaches the topics' subscribers in other processes.
	bus bus.Bus
	// busSubscriptions holds the function that ends the system's subscription of a topic at the bus.
	// NOTE: An entry lasts until the topic loses its last subscriber. SubscribeLocalOnly adds none.
	busSubscriptions map[actorsys.TopicAddress]func()
	// names registers each actor that SpawnNamed started under its name.
	names bus.Registry
	// stopped refuses new actors.
	stopped bool //exhaustruct:optional
	// stop does the work of Stop once and returns its error each time.
	stop   func() error //exhaustruct:optional set by newActorSystem
	record eventlog.Recorder
	// globalViewDebugEvents makes the ViewDebugEvents topics use the bus too.
	globalViewDebugEvents bool //exhaustruct:optional set by WithGlobalViewDebugEvents
}

// Option configures a new [ActorSystem].
type Option func(*ActorSystem)

// WithEventLog calls record after each call or cast of an actor.
// The entry of a call comes before its reply. Actors run record concurrently.
func WithEventLog(record eventlog.Recorder) Option {
	return func(s *ActorSystem) { s.record = record }
}

// WithGlobalViewDebugEvents sends and receives the debug events of views over the bus too.
func WithGlobalViewDebugEvents() Option {
	return func(s *ActorSystem) { s.globalViewDebugEvents = true }
}

// NewActorSystem returns an actor system without processes.
func NewActorSystem() *ActorSystem {
	s, err := NewActorSystemWith(bus.Local(), bus.LocalRegistry())
	if err != nil {
		panic(err) // the local bus serves every node
	}
	return s
}

// NewActorSystemWith returns an actor system that reaches the topics and processes of other nodes on the bus,
// and keeps the names of its actors in the registry.
//
// It returns the error of a bus that refuses to serve the system's node.
func NewActorSystemWith(on bus.Bus, names bus.Registry, opts ...Option) (*ActorSystem, error) {
	return newActorSystem(rand.Text()[:nodeLength], on, names, opts...)
}

func newActorSystem(node string, on bus.Bus, names bus.Registry, opts ...Option) (*ActorSystem, error) {
	s := &ActorSystem{
		node:             node,
		processes:        map[actorsys.PID]actorsys.Process{},
		topics:           map[actorsys.TopicAddress]map[actorsys.PID]struct{}{},
		bus:              on,
		busSubscriptions: map[actorsys.TopicAddress]func(){},
		names:            names,
		record:           eventlog.Discard,
	}
	for _, opt := range opts {
		opt(s)
	}
	stopServing, err := on.Serve(node, incoming{system: s})
	if err != nil {
		return nil, fmt.Errorf("native: the node %s takes no message from other nodes: %w", node, err)
	}
	leave, err := names.Join(node, s.reportConflict)
	if err != nil {
		stopServing()
		return nil, fmt.Errorf("native: the node %s joins no registry: %w", node, err)
	}
	s.stop = sync.OnceValue(func() error {
		err := s.killProcesses()
		leave()
		stopServing()
		return err
	})
	return s, nil
}

// Stop ends every actor, frees their names and takes no more messages from other nodes.
//
// It cancels the context of the actors' handlers and waits stopWait at most.
// Its error names each actor whose handler still runs then. A later spawn
// returns an error, and a second Stop returns the first one's error.
func (s *ActorSystem) Stop() error { return s.stop() }

// Spawn starts an actor by the spec and returns its PID after the factory and OnInit.
// A failed start returns its error and leaves no process and no subscription.
func (s *ActorSystem) Spawn(spec actor.Spec) (actorsys.PID, error) {
	p, err := s.registerActor(spec, "")
	if err != nil {
		return actorsys.PID{}, err
	}
	return s.start(p)
}

// SpawnNamed starts an actor by the spec under the name, unless an actor of the spec is registered under it.
// It returns that actor's PID and false then, without a start, and before that actor's own start has ended.
// The name is free again when the actor has ended, or when its start failed.
// Each spec has its own names, so actors of two specs can be registered under one name at once.
func (s *ActorSystem) SpawnNamed(ctx context.Context, spec actor.Spec, name string) (holder actorsys.PID, started bool, err error) {
	if name == "" {
		return actorsys.PID{}, false, fmt.Errorf("native: spawn %s as %q: %w", spec.Name(), name, errNoName)
	}
	// NOTE: The process exists before Register, so a call to the new holder waits for its start.
	p, err := s.registerActor(spec, name)
	if err != nil {
		return actorsys.PID{}, false, err
	}
	holder, err = s.names.Register(ctx, registryKey(spec.Name(), name), p.self)
	if err != nil || holder != p.self {
		s.unregisterUnstarted(p)
	}
	if err != nil {
		return actorsys.PID{}, false, fmt.Errorf("native: spawn %s as %q: %w", spec.Name(), name, err)
	}
	if holder != p.self {
		return holder, false, nil
	}
	holder, err = s.start(p)
	return holder, err == nil, err
}

// Whereis returns the actor of the named spec registered under the name, and false for a name free in that spec.
func (s *ActorSystem) Whereis(ctx context.Context, spec, name string) (actorsys.PID, bool, error) {
	holder, held, err := s.names.Whereis(ctx, registryKey(spec, name))
	if err != nil {
		return actorsys.PID{}, false, fmt.Errorf("native: whereis %s %q: %w", spec, name, err)
	}
	return holder, held, nil
}

// Call runs the named handler on the process to and returns its reply.
// It returns the error of ctx when ctx ends before the handler's result.
// After an error of ctx the handler may still run.
// A process of another node gets the arguments, and returns the reply, in their JSON form.
func (s *ActorSystem) Call(ctx context.Context, to actorsys.PID, m actorsys.Message) (any, error) {
	if to.Node != s.node {
		return s.bus.Call(ctx, to, bus.Message{Name: m.Name, Args: m.Args, Cause: m.Cause}, m.ResultType) //nolint:wrapcheck // the bus names the call
	}
	return s.callHere(ctx, to, m)
}

// callHere is Call for a process of this node.
func (s *ActorSystem) callHere(ctx context.Context, to actorsys.PID, m actorsys.Message) (any, error) {
	running, ok := s.process(to)
	if !ok {
		return nil, fmt.Errorf("native: call %s on %v: %w", m.Name, to, actorsys.ErrNoProcess)
	}
	v, err := running.Call(ctx, m)
	if err != nil {
		return v, fmt.Errorf("native: call %s on %s: %w", m.Name, running, err)
	}
	return v, nil
}

// Cast enqueues the message to the actor's handler. The handler method on the actor type
// must have no return value (use Call for those). The method never waits for the recipient.
// An actor inside its start takes the message and handles it after OnInit.
// A cast to a process of another node returns once the bus took the message.
func (s *ActorSystem) Cast(ctx context.Context, to actorsys.PID, m actorsys.Message) error {
	if to.Node != s.node {
		return s.bus.Cast(to, bus.Message{Name: m.Name, Args: m.Args, Cause: m.Cause}) //nolint:wrapcheck // the bus names the cast
	}
	running, ok := s.process(to)
	if !ok {
		return fmt.Errorf("native: cast %s to %v: %w", m.Name, to, actorsys.ErrNoProcess)
	}
	if err := running.Cast(ctx, m); err != nil {
		return fmt.Errorf("native: cast %s to %s: %w", m.Name, running, err)
	}
	return nil
}

// Kill ends the actor to after the handler that runs at that moment; its queued messages do not run.
// It cancels the context of the actor's handlers, with ErrNoProcess as the cause.
// It returns without waiting for the end, so an actor can kill itself inside a handler.
func (s *ActorSystem) Kill(to actorsys.PID) error {
	// TODO(bilus): Kill a process of another node through the bus.
	if to.Node != s.node {
		return fmt.Errorf("native: kill %v: %w", to, errKillOtherNode)
	}
	running, ok := s.process(to)
	if !ok {
		return fmt.Errorf("native: kill %v: %w", to, actorsys.ErrNoProcess)
	}
	// TODO(bilus): Kill a view; its browser would mount a new one.
	p, ok := running.(*actorProcess)
	if !ok {
		return fmt.Errorf("native: kill %s: %w", running, errKillView)
	}
	p.kill()
	return nil
}

var (
	errNoName         = errors.New("the name is empty")
	errStopped        = errors.New("the actor system is stopped")
	errStillRuns      = errors.New("its handler still runs")
	errNeverStarted   = errors.New("the actor never started, since another process holds its name")
	errKillOtherNode  = errors.New("the kill of a process of another node is not supported")
	errKillView       = errors.New("the kill of a view is not supported")
	errNeedsCall      = errors.New("the handler returns a result, so its caller must use Call")
	errGoroutineEnded = errors.New("the actor's goroutine ended")
)

// nodeLength is the number of random characters in a node's name: 60 bits.
const nodeLength = 12

// stopWait bounds the wait of Stop for the handlers that run.
const stopWait = 5 * time.Second

// process returns what runs under the PID on this node.
func (s *ActorSystem) process(self actorsys.PID) (actorsys.Process, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	running, ok := s.processes[self]
	return running, ok
}

// incoming hands a system the messages that other nodes cast to its processes.
type incoming struct {
	system *ActorSystem
}

func (in incoming) Params(to actorsys.PID, method string) ([]reflect.Type, error) {
	running, ok := in.system.process(to)
	if !ok {
		return nil, fmt.Errorf("native: %s for %v: %w", method, to, actorsys.ErrNoProcess)
	}
	params, ok := running.Params(method)
	if !ok {
		return nil, fmt.Errorf("native: %s has no handler %s: %w", running, method, bus.ErrBadCall)
	}
	return params, nil
}

// Cast queues the message without waiting, so no process holds up the node's other messages.
func (in incoming) Cast(to actorsys.PID, m bus.Message) error {
	running, ok := in.system.process(to)
	if !ok {
		return fmt.Errorf("native: cast %s to %v: %w", m.Name, to, actorsys.ErrNoProcess)
	}
	if !running.Deliver(actorsys.Message{Name: m.Name, Args: m.Args, Cause: m.Cause}) {
		return fmt.Errorf("native: cast %s to %s: %w", m.Name, running, actorsys.ErrNoProcess)
	}
	return nil
}

func (in incoming) Call(ctx context.Context, to actorsys.PID, m bus.Message) (any, error) {
	return in.system.callHere(ctx, to, actorsys.Message{Name: m.Name, Args: m.Args, Cause: m.Cause})
}

// reportConflict casts the lost name to the actor that held it; the actor's handler decides whether it ends.
// The actor gets the name of its spawn, without its spec.
func (s *ActorSystem) reportConflict(conflict bus.NameConflict) {
	running, _ := s.process(conflict.Loser)
	p, ok := running.(*actorProcess)
	if !ok {
		return // the loser has ended
	}
	conflict.Name = strings.TrimPrefix(conflict.Name, registryKey(p.spec.Name(), ""))
	err := s.Cast(context.Background(), conflict.Loser, actor.NameConflictMessage(conflict))
	if err != nil && !errors.Is(err, actorsys.ErrNoProcess) {
		log.Printf("native: %v keeps the name %q that %v took: %v", conflict.Loser, conflict.Name, conflict.Winner, err)
	}
}

// registryKey returns the registry's key of a name among the actors of one spec.
func registryKey(spec, name string) string { return spec + "/" + name }

// killProcesses refuses new actors, kills those of this node and waits for their ends.
func (s *ActorSystem) killProcesses() error {
	s.mu.Lock()
	s.stopped = true
	var running []*actorProcess
	for _, p := range s.processes {
		if p, ok := p.(*actorProcess); ok {
			running = append(running, p)
		}
	}
	s.mu.Unlock()
	for _, p := range running {
		p.kill()
	}
	timeout, cancel := context.WithTimeout(context.Background(), stopWait)
	defer cancel()
	var errs []error
	for _, p := range running {
		if !p.endsBefore(timeout) {
			errs = append(errs, fmt.Errorf("native: stop %s: %w", p, errStillRuns))
		}
	}
	return errors.Join(errs...)
}

// registerActor gives a new actor its PID and returns it before its start; name is empty for an actor without a name.
// It returns an error once the system is stopped.
func (s *ActorSystem) registerActor(spec actor.Spec, name string) (*actorProcess, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return nil, fmt.Errorf("native: spawn %s: %w", spec.Name(), errStopped)
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	p := &actorProcess{
		spec:  spec,
		self:  s.nextPID(),
		name:  name,
		ready: make(chan struct{}),
		ended: make(chan struct{}),
		ctx:   ctx,
		kill:  func() { cancel(actorsys.ErrNoProcess) },
		inbox: mailbox.New[actorsys.Message](),
	}
	s.processes[p.self] = p
	return p, nil
}

// start runs the registered actor and returns its PID after the factory and OnInit.
func (s *ActorSystem) start(p *actorProcess) (actorsys.PID, error) {
	safe.Go(func() error {
		s.run(p)
		return nil
	})
	<-p.ready
	if p.err != nil {
		return actorsys.PID{}, p.err
	}
	return p.self, nil
}

// unregisterUnstarted removes a registered actor that never starts.
func (s *ActorSystem) unregisterUnstarted(p *actorProcess) {
	s.mu.Lock()
	delete(s.processes, p.self)
	s.mu.Unlock()
	p.err = errNeverStarted
	close(p.ready)
	p.inbox.Close()
	close(p.ended)
}

// nextPID returns an unused PID of this node; the caller holds mu.
func (s *ActorSystem) nextPID() actorsys.PID {
	s.lastID++
	return actorsys.PID{Node: s.node, ID: s.lastID}
}

// actorProcess is one actor: its handlers run in turn on the goroutine that reads inbox.
type actorProcess struct {
	spec  actor.Spec
	self  actorsys.PID
	name  string        // the registered name; empty for an actor without one
	ready chan struct{} // closed when the factory and OnInit have ended
	err   error         //exhaustruct:optional the failure of the start; set before ready closes
	ended chan struct{} // closed when the actor's goroutine has ended
	inbox *mailbox.Mailbox[actorsys.Message]

	// ctx is the context of the factory, OnInit and every handler; kill cancels it.
	ctx context.Context //nolint:containedctx // the context lives as long as the actor, not as long as one call
	// kill makes the actor end after the handler that runs now; a second kill changes nothing.
	kill func()
}

// String returns the spec's name and the PID, for errors and the log.
func (p *actorProcess) String() string { return fmt.Sprintf("%s %v", p.spec.Name(), p.self) }

// Call waits for the actor's start, queues the named handler and returns its reply.
// It returns ErrNoProcess for an actor whose start failed.
func (p *actorProcess) Call(ctx context.Context, m actorsys.Message) (any, error) {
	if _, err := p.handler(ctx, m.Name); err != nil {
		return nil, err
	}
	call := m.ExpectReply()
	if !p.inbox.Put(call) {
		return nil, actorsys.ErrNoProcess
	}
	select {
	case res := <-call.Result():
		return res.Value, res.Err
	case <-p.ended:
		select {
		case res := <-call.Result(): // the handler replied and the actor ended after it
			return res.Value, res.Err
		default:
			return nil, actorsys.ErrNoProcess
		}
	case <-ctx.Done():
		return nil, ctx.Err() //nolint:wrapcheck // the actor system names the call
	}
}

// Cast queues the named handler without waiting for the actor's start.
// NOTE: The handler runs after OnInit, and a failed start drops the message.
func (p *actorProcess) Cast(_ context.Context, m actorsys.Message) error {
	mode, err := p.mode(m.Name)
	if err != nil {
		return err
	}
	if mode != actor.DispatchCast {
		return errNeedsCall
	}
	if !p.inbox.Put(m) {
		return actorsys.ErrNoProcess
	}
	return nil
}

// handler waits for the actor's start until ctx ends and returns how a caller reaches the named handler.
func (p *actorProcess) handler(ctx context.Context, method string) (actor.DispatchMode, error) {
	select {
	case <-p.ready:
	case <-ctx.Done():
		return actor.DispatchNone, ctx.Err() //nolint:wrapcheck // the actor system names the call
	}
	if p.err != nil {
		return actor.DispatchNone, actorsys.ErrNoProcess
	}
	return p.mode(method)
}

// mode returns how a caller reaches the named handler, without waiting for the actor's start.
func (p *actorProcess) mode(method string) (actor.DispatchMode, error) {
	mode := p.spec.DispatchMode(method)
	if mode == actor.DispatchNone {
		return actor.DispatchNone, fmt.Errorf("actor spec %s has no handler %s: %w", p.spec.Name(), method, bus.ErrBadCall)
	}
	return mode, nil
}

// Params returns the parameter types of the named handler of the actor's spec.
func (p *actorProcess) Params(method string) ([]reflect.Type, bool) { return p.spec.Params(method) }

// endsBefore waits for the actor's end and reports whether it came before the end of ctx.
func (p *actorProcess) endsBefore(ctx context.Context) bool {
	select {
	case <-p.ended:
		return true
	case <-ctx.Done():
	}
	// Both can be ready, and select then picks either.
	select {
	case <-p.ended:
		return true
	default:
		return false
	}
}

// Deliver queues a topic's message as a cast; only an ended actor refuses it.
func (p *actorProcess) Deliver(m actorsys.Message) bool { return p.inbox.Put(m) }

// newEventLogEntry describes the message m after the actor p handled it with this result.
func newEventLogEntry(p *actorProcess, id bus.EventID, m actorsys.Message, handlerStart time.Time, handlerDuration time.Duration, value any, err error) eventlog.Loggable {
	entry := eventlog.Entry{
		ID:       id,
		Cause:    m.Cause,
		Start:    handlerStart,
		Process:  p.spec.Name(),
		Name:     m.Name,
		Duration: handlerDuration,
		Err:      eventlog.FormatError(err),
	}
	args := eventlog.FormatArgs(m.Args)
	if m.ExpectsReply() {
		return eventlog.CallEntry{Entry: entry, Args: args, Reply: eventlog.FormatValue(value)}
	}
	return eventlog.CastEntry{Entry: entry, Args: args}
}

// run starts the actor by its spec and then runs its handlers in turn, on the actor's own goroutine.
// When that goroutine ends, by a failed start, a kill or runtime.Goexit, it removes p with its subscriptions.
func (s *ActorSystem) run(p *actorProcess) {
	started := false
	defer func() {
		s.mu.Lock()
		s.unregister(p.self)
		s.mu.Unlock()
		if p.name != "" {
			if err := s.names.Unregister(registryKey(p.spec.Name(), p.name), p.self); err != nil {
				log.Printf("native: the name %q of %s stays taken: %v", p.name, p, err)
			}
		}
		if !started {
			p.err = fmt.Errorf("native: start actor %s: %w", p, cmp.Or(p.err, errGoroutineEnded))
			close(p.ready)
		}
		p.inbox.Close()
		close(p.ended)
		p.kill() // frees the context of an actor whose start failed
	}()
	root := new(url.URL)
	root.Path = "/"
	lv := livectx.WithActors(livectx.New(p.ctx, "", root, nil, false), s)
	var dispatch actor.DispatchFn
	p.err = safe.Run(func() (err error) {
		dispatch, err = p.spec.New(lv, p.self)
		return err //nolint:wrapcheck // the deferred function names the start
	})
	if p.err != nil {
		return
	}
	started = true
	close(p.ready)
	for number := uint64(1); ; number++ {
		// NOTE: A kill ends Take also when messages wait.
		m, ok := p.inbox.Take(p.ctx.Done())
		if !ok {
			return
		}
		id := bus.EventID{Process: p.self, Number: number}
		handlerCtx := livectx.WithCause(lv, m.Cause.Next(id))
		handlerStart := time.Now()
		var value any
		// A panic becomes the error of its own call; the actor goes on.
		err := safe.Run(func() (err error) {
			value, err = dispatch(handlerCtx, m)
			return err
		})
		handlerDuration := time.Since(handlerStart)
		s.record(err, func() eventlog.Loggable { return newEventLogEntry(p, id, m, handlerStart, handlerDuration, value, err) })
		switch {
		case m.ExpectsReply():
			m.Reply(value, err)
		case err != nil:
			log.Printf("native: cast %s to %s: %v", m.Name, p, err)
		}
	}
}
