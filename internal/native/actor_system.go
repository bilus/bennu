package native //nolint:revive // native.go holds the package comment

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"net/url"
	"sync"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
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
	// NOTE: detach drops a PID, so each PID here has an entry in processes.
	topics map[actorsys.TopicAddress]map[actorsys.PID]struct{}
	// bus reaches the topics' subscribers in other processes.
	bus bus.Bus
	// feeds holds, per topic with subscribers, the function that ends the bus's delivery to this system.
	// NOTE: Subscribe and unregister keep its keys equal to those of topics.
	feeds map[actorsys.TopicAddress]func()
}

// NewActorSystem returns an actor system without processes.
func NewActorSystem() *ActorSystem { return NewActorSystemWith(bus.Local()) }

// NewActorSystemWith returns an actor system whose topics also reach the other processes on the bus.
func NewActorSystemWith(on bus.Bus) *ActorSystem { return newActorSystem(rand.Text()[:nodeLength], on) }

func newActorSystem(node string, on bus.Bus) *ActorSystem {
	return &ActorSystem{
		node:      node,
		processes: map[actorsys.PID]actorsys.Process{},
		topics:    map[actorsys.TopicAddress]map[actorsys.PID]struct{}{},
		bus:       on,
		feeds:     map[actorsys.TopicAddress]func(){},
	}
}

// Spawn starts an actor by the spec and returns its PID after the factory and Init.
// A failed start returns its error and leaves no process and no subscription.
func (s *ActorSystem) Spawn(spec actor.Spec) (actorsys.PID, error) {
	s.mu.Lock()
	self := s.nextPID()
	p := &actorProcess{
		spec:  spec,
		self:  self,
		ready: make(chan struct{}),
		ended: make(chan struct{}),
		inbox: make(chan actorsys.Message, inboxSize),
	}
	s.processes[self] = p
	s.mu.Unlock()
	safe.Go(func() error {
		s.run(p)
		return nil
	})
	<-p.ready
	if p.err != nil {
		return actorsys.PID{}, p.err
	}
	return self, nil
}

// Call runs the named handler on the process to and returns its reply.
// It returns the error of ctx when ctx ends before the handler's result.
// After an error of ctx the handler may still run.
func (s *ActorSystem) Call(ctx context.Context, to actorsys.PID, m actorsys.Message) (any, error) {
	s.mu.Lock()
	running, ok := s.processes[to]
	s.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("native: call %s on %v: %w", m.Name, to, actorsys.ErrNoProcess)
	}
	v, err := running.Call(ctx, m)
	if err != nil {
		return v, fmt.Errorf("native: call %s on %s: %w", m.Name, running, err)
	}
	return v, nil
}

// Send enqueues the message to the actor's handler. The handler method on the actor type
// must have no return value (use Call for those). The method blocks if the recipient's
// mailbox is full, until ctx ends; a view with a full mailbox refuses the message.
// An actor inside its start takes the message and handles it after Init.
func (s *ActorSystem) Send(ctx context.Context, to actorsys.PID, m actorsys.Message) error {
	s.mu.Lock()
	running, ok := s.processes[to]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("native: send %s to %v: %w", m.Name, to, actorsys.ErrNoProcess)
	}
	if err := running.Send(ctx, m); err != nil {
		return fmt.Errorf("native: send %s to %s: %w", m.Name, running, err)
	}
	return nil
}

var (
	errNeedsCall      = errors.New("the handler returns a result, so its caller must use Call")
	errGoroutineEnded = errors.New("the actor's goroutine ended")
)

// nodeLength is the number of random characters in a node's name: 60 bits.
const nodeLength = 12

// inboxSize bounds the waiting calls of one actor; callers of a full actor wait for room.
const inboxSize = 64

// nextPID returns an unused PID of this node; the caller holds mu.
func (s *ActorSystem) nextPID() actorsys.PID {
	s.lastID++
	return actorsys.PID{Node: s.node, ID: s.lastID}
}

// actorProcess is one actor: its handlers run in turn on the goroutine that reads inbox.
type actorProcess struct {
	spec  actor.Spec
	self  actorsys.PID
	ready chan struct{} // closed when the factory and Init have ended
	err   error         //exhaustruct:optional the failure of the start; set before ready closes
	ended chan struct{} // closed when the actor's goroutine has ended
	inbox chan actorsys.Message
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
	select {
	case p.inbox <- call:
	case <-p.ended:
		return nil, actorsys.ErrNoProcess
	case <-ctx.Done():
		return nil, ctx.Err() //nolint:wrapcheck // the actor system names the call
	}
	select {
	case res := <-call.Result():
		return res.Value, res.Err
	case <-p.ended:
		return nil, actorsys.ErrNoProcess
	case <-ctx.Done():
		return nil, ctx.Err() //nolint:wrapcheck // the actor system names the call
	}
}

// Send queues the named handler without waiting for the actor's start, and waits for room until ctx ends.
// NOTE: The handler runs after Init, and a failed start drops the message.
func (p *actorProcess) Send(ctx context.Context, m actorsys.Message) error {
	mode, err := p.mode(m.Name)
	if err != nil {
		return err
	}
	if mode != actor.DispatchSend {
		return errNeedsCall
	}
	select {
	case <-p.ended:
		return actorsys.ErrNoProcess
	default:
	}
	select {
	case p.inbox <- m:
		return nil
	case <-p.ended:
		return actorsys.ErrNoProcess
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck // the actor system names the send
	}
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
		return actor.DispatchNone, fmt.Errorf("actor spec %s has no handler %s", p.spec.Name(), method)
	}
	return mode, nil
}

// Deliver queues a topic's message as a send; a full inbox refuses it.
func (p *actorProcess) Deliver(m actorsys.Message) bool {
	select {
	case p.inbox <- m:
		return true
	default:
		return false
	}
}

// run starts the actor by its spec and then runs its handlers in turn, on the actor's own goroutine.
// When that goroutine ends, by a failed start or by runtime.Goexit, it removes p with its subscriptions.
func (s *ActorSystem) run(p *actorProcess) {
	started := false
	defer func() {
		s.mu.Lock()
		s.unregister(p.self)
		s.mu.Unlock()
		if !started {
			p.err = fmt.Errorf("native: start actor %s: %w", p, cmp.Or(p.err, errGoroutineEnded))
			close(p.ready)
		}
		close(p.ended)
	}()
	root := new(url.URL)
	root.Path = "/"
	lv := livectx.WithActors(livectx.New(context.Background(), "", root, nil, false), s)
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
	for m := range p.inbox {
		var value any
		// A panic becomes the error of its own call; the actor goes on.
		err := safe.Run(func() (err error) {
			value, err = dispatch(lv, m)
			return err
		})
		switch {
		case m.ExpectsReply():
			m.Reply(value, err)
		case err != nil:
			log.Printf("native: send %s to %s: %v", m.Name, p, err)
		}
	}
}
