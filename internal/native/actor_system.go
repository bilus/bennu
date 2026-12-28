package native //nolint:revive // native.go holds the package comment

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"net/url"
	"sync"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/safe"
)

// ActorSystem is an implementation of an actor system using goroutines.
type ActorSystem struct {
	mu sync.Mutex //exhaustruct:optional
	// processes holds what runs under each PID: a view or an actor.
	processes map[actorsys.PID]actorsys.Process
	lastPID   actorsys.PID //exhaustruct:optional the newest PID
	// topics holds the processes that subscribed; no entry for a topic without subscribers.
	// NOTE: detach drops a PID, so each PID here has an entry in processes.
	topics map[actorsys.TopicAddress]map[actorsys.PID]struct{}
}

// NewActorSystem returns an actor system without processes.
func NewActorSystem() *ActorSystem {
	return &ActorSystem{
		processes: map[actorsys.PID]actorsys.Process{},
		topics:    map[actorsys.TopicAddress]map[actorsys.PID]struct{}{},
	}
}

// Spawn starts an actor by the spec and returns its PID after the factory and Init.
// A failed start returns its error and leaves no process and no subscription.
func (s *ActorSystem) Spawn(spec actor.Spec) (actorsys.PID, error) {
	s.mu.Lock()
	s.lastPID++
	self := s.lastPID
	p := &process{
		spec:  spec,
		self:  self,
		ready: make(chan struct{}),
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
		return 0, p.err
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
		if p, ok := running.(*process); ok {
			return nil, fmt.Errorf("native: call %s on %s: %w", m.Name, p, err)
		}
		return nil, fmt.Errorf("native: call %s on %v: %w", m.Name, to, err)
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
	p, ok := running.(*process)
	if !ok {
		if !running.Deliver(m) {
			return fmt.Errorf("native: send %s to %v: the view took no message, since its mailbox is full or it has ended", m.Name, to)
		}
		return nil
	}
	// NOTE: No wait for the start: the handler runs after Init, and a failed start drops the message.
	mode, err := p.mode(m.Name)
	if err != nil {
		return fmt.Errorf("native: send %s to %s: %w", m.Name, p, err)
	}
	if mode != actor.DispatchSend {
		return fmt.Errorf("native: send %s to %s: the handler returns a result, so its caller must use Call", m.Name, p)
	}
	select {
	case p.inbox <- m:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("native: send %s to %s: %w", m.Name, p, ctx.Err())
	}
}

// inboxSize bounds the waiting calls of one actor; callers of a full actor wait for room.
const inboxSize = 64

// process is one actor: its handlers run in turn on the goroutine that reads inbox.
type process struct {
	spec  actor.Spec
	self  actorsys.PID
	ready chan struct{} // closed when the factory and Init have ended
	err   error         //exhaustruct:optional the failure of the start; set before ready closes
	inbox chan actorsys.Message
}

// String returns the spec's name and the PID, for errors and the log.
func (p *process) String() string { return fmt.Sprintf("%s %v", p.spec.Name(), p.self) }

// Call waits for the actor's start, queues the named handler and returns its reply.
// It returns ErrNoProcess for an actor whose start failed.
func (p *process) Call(ctx context.Context, m actorsys.Message) (any, error) {
	if _, err := p.handler(ctx, m.Name); err != nil {
		return nil, err
	}
	call := m.ExpectReply()
	select {
	case p.inbox <- call:
	case <-ctx.Done():
		return nil, ctx.Err() //nolint:wrapcheck // the actor system names the call
	}
	select {
	case res := <-call.Result():
		return res.Value, res.Err
	case <-ctx.Done():
		return nil, ctx.Err() //nolint:wrapcheck // the actor system names the call
	}
}

// handler waits for the actor's start until ctx ends and returns how a caller reaches the named handler.
func (p *process) handler(ctx context.Context, method string) (actor.DispatchMode, error) {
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
func (p *process) mode(method string) (actor.DispatchMode, error) {
	mode := p.spec.DispatchMode(method)
	if mode == actor.DispatchNone {
		return actor.DispatchNone, fmt.Errorf("actor spec %s has no handler %s", p.spec.Name(), method)
	}
	return mode, nil
}

// Deliver queues a topic's message as a send; a full inbox refuses it.
func (p *process) Deliver(m actorsys.Message) bool {
	select {
	case p.inbox <- m:
		return true
	default:
		return false
	}
}

// run starts the actor by its spec and then runs its handlers in turn, on the actor's own goroutine.
// After a failed start it removes p with its subscriptions.
func (s *ActorSystem) run(p *process) {
	root := new(url.URL)
	root.Path = "/"
	lv := livectx.WithActors(livectx.New(context.Background(), "", root, nil, false), s)
	var dispatch actor.DispatchFn
	var failed error
	panicked := safe.Run(func() error {
		dispatch, failed = p.spec.New(lv, p.self)
		return nil
	})
	if err := cmp.Or(panicked, failed); err != nil {
		s.mu.Lock()
		s.detach(p.self)
		s.mu.Unlock()
		p.err = fmt.Errorf("native: start actor %s: %w", p, err)
		close(p.ready)
		return
	}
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
