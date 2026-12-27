package native //nolint:revive // native.go holds the package comment

import (
	"cmp"
	"context"
	"errors"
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
		label: fmt.Sprintf("%s %v", spec.Name(), self),
		ready: make(chan struct{}),
		inbox: make(chan request, inboxSize),
	}
	s.processes[self] = p
	s.mu.Unlock()
	safe.Go(func() error {
		s.run(p, self)
		return nil
	})
	<-p.ready
	if p.err != nil {
		return 0, p.err
	}
	return self, nil
}

// Call runs the named handler on the actor to and returns its reply.
// It returns the error of ctx when ctx ends before the handler's result.
// After an error of ctx the handler may still run.
func (s *ActorSystem) Call(ctx context.Context, to actorsys.PID, m actorsys.Message) (any, error) {
	p, _, err := s.handlerAt(ctx, to, m.Name)
	if err != nil {
		return nil, fmt.Errorf("native: call %s on %v: %w", m.Name, to, err)
	}
	req := request{Message: m, reply: make(chan result, 1)}
	select {
	case p.inbox <- req:
	case <-ctx.Done():
		return nil, fmt.Errorf("native: call %s on %s: %w", m.Name, p.label, ctx.Err())
	}
	select {
	case res := <-req.reply:
		if res.err != nil {
			return nil, fmt.Errorf("native: call %s on %s: %w", m.Name, p.label, res.err)
		}
		return res.value, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("native: call %s on %s: %w", m.Name, p.label, ctx.Err())
	}
}

// Send queues the named handler on the process to and returns before the handler runs.
// It refuses an actor's handler with a result, whose caller must use Call.
// It waits for room in an actor's full inbox until ctx ends; a view with a full mailbox refuses the message.
func (s *ActorSystem) Send(ctx context.Context, to actorsys.PID, m actorsys.Message) error {
	if view, ok := s.viewAt(to); ok {
		if !view.Deliver(m) {
			return fmt.Errorf("native: send %s to %v: the view took no message, since its mailbox is full or it has ended", m.Name, to)
		}
		return nil
	}
	p, mode, err := s.handlerAt(ctx, to, m.Name)
	if err != nil {
		return fmt.Errorf("native: send %s to %v: %w", m.Name, to, err)
	}
	if mode != actor.DispatchSend {
		return fmt.Errorf("native: send %s to %s: the handler returns a result, so its caller must use Call", m.Name, p.label)
	}
	select {
	case p.inbox <- request{Message: m, reply: nil}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("native: send %s to %s: %w", m.Name, p.label, ctx.Err())
	}
}

// inboxSize bounds the waiting calls of one actor; callers of a full actor wait for room.
const inboxSize = 64

// process is one actor: its handlers run in turn on the goroutine that reads inbox.
type process struct {
	spec  actor.Spec
	label string        // the spec's name and the PID, for errors and the log
	ready chan struct{} // closed when the factory and Init have ended
	err   error         //exhaustruct:optional the failure of the start; set before ready closes
	inbox chan request
}

// Deliver queues a topic's message as a send; a full inbox refuses it.
func (p *process) Deliver(m actorsys.Message) bool {
	select {
	case p.inbox <- request{Message: m, reply: nil}:
		return true
	default:
		return false
	}
}

// request is one call waiting for its actor.
type request struct {
	actorsys.Message

	reply chan result // nil for a send; buffered, so the actor never waits for a caller that left
}

// result is a handler's reply and error.
type result struct {
	value any
	err   error
}

// viewAt returns the view that runs under the PID, if a view does.
func (s *ActorSystem) viewAt(to actorsys.PID) (actorsys.Process, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	running, ok := s.processes[to]
	if _, isActor := running.(*process); !ok || isActor {
		return nil, false
	}
	return running, true
}

// handlerAt returns the started actor to and how a caller reaches its named handler.
// It waits for the actor's start until ctx ends.
func (s *ActorSystem) handlerAt(ctx context.Context, to actorsys.PID, method string) (*process, actor.DispatchMode, error) {
	s.mu.Lock()
	running, ok := s.processes[to]
	s.mu.Unlock()
	if !ok {
		return nil, actor.DispatchNone, actorsys.ErrNoProcess
	}
	p, ok := running.(*process)
	if !ok {
		// TODO(bilus): Call a view by its PID.
		return nil, actor.DispatchNone, errors.New("a call to a view is not supported")
	}
	select {
	case <-p.ready:
	case <-ctx.Done():
		return nil, actor.DispatchNone, ctx.Err() //nolint:wrapcheck // Call and Send name the call
	}
	if p.err != nil {
		return nil, actor.DispatchNone, actorsys.ErrNoProcess
	}
	mode := p.spec.DispatchMode(method)
	if mode == actor.DispatchNone {
		return nil, actor.DispatchNone, fmt.Errorf("actor spec %s has no handler %s", p.spec.Name(), method)
	}
	return p, mode, nil
}

// run starts the actor by its spec and then runs its handlers in turn, on the actor's own goroutine.
// After a failed start it removes p with its subscriptions.
func (s *ActorSystem) run(p *process, self actorsys.PID) {
	root := new(url.URL)
	root.Path = "/"
	lv := livectx.WithActors(livectx.New(context.Background(), "", root, nil, false), s)
	var dispatch actor.DispatchFn
	var failed error
	panicked := safe.Run(func() error {
		dispatch, failed = p.spec.New(lv, self)
		return nil
	})
	if err := cmp.Or(panicked, failed); err != nil {
		s.mu.Lock()
		s.detach(self)
		s.mu.Unlock()
		p.err = fmt.Errorf("native: start actor %s: %w", p.label, err)
		close(p.ready)
		return
	}
	close(p.ready)
	for req := range p.inbox {
		var res result
		// A panic becomes the error of its own call; the actor goes on.
		res.err = safe.Run(func() (err error) {
			res.value, err = dispatch(lv, req.Message)
			return err
		})
		switch {
		case req.reply != nil:
			req.reply <- res
		case res.err != nil:
			log.Printf("native: send %s to %s: %v", req.Name, p.label, res.err)
		}
	}
}
