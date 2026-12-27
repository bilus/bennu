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
	mu     sync.Mutex //exhaustruct:optional
	specs  map[string]actor.Spec
	actors map[actorsys.ActorAddress]*process
	// processes holds what runs under each PID, for the delivery of a topic's messages.
	// TODO(bilus): Hold the actors here too, in place of the field actors.
	processes map[actorsys.PID]actorsys.Process
	lastPID   actorsys.PID //exhaustruct:optional the newest PID
	// topics holds the processes that subscribed; no entry for a topic without subscribers.
	// NOTE: DetachView drops a view's PID, so each PID here has an entry in processes.
	topics map[actorsys.TopicAddress]map[actorsys.PID]struct{}
}

// NewActorSystem returns an actor system without specs and without actors.
func NewActorSystem() *ActorSystem {
	return &ActorSystem{
		specs:     map[string]actor.Spec{},
		actors:    map[actorsys.ActorAddress]*process{},
		processes: map[actorsys.PID]actorsys.Process{},
		topics:    map[actorsys.TopicAddress]map[actorsys.PID]struct{}{},
	}
}

// Register makes the spec's actors available to Call and Send; each spec registers once.
func (s *ActorSystem) Register(spec actor.Spec) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if spec.Name() == "" {
		return fmt.Errorf("native: register an actor spec: the name is empty")
	}
	if _, ok := s.specs[spec.Name()]; ok {
		return fmt.Errorf("native: actor spec %s is registered already", spec.Name())
	}
	s.specs[spec.Name()] = spec
	return nil
}

// Call runs the named handler on the actor at to and returns its reply.
// It starts the actor at the first call for its address.
// It returns the error of ctx when ctx ends before the actor's start or the handler's result.
// After an error of ctx the handler may still run.
func (s *ActorSystem) Call(ctx context.Context, to actorsys.ActorAddress, m actorsys.Message) (any, error) {
	spec, _, err := s.handlerAt(to, m.Name)
	if err != nil {
		return nil, err
	}
	p, err := s.started(ctx, to, spec)
	if err != nil {
		return nil, err
	}
	req := request{Message: m, reply: make(chan result, 1)}
	select {
	case p.inbox <- req:
	case <-ctx.Done():
		return nil, fmt.Errorf("native: call %s on %s/%s: %w", m.Name, to.Spec, to.Key, ctx.Err())
	}
	select {
	case res := <-req.reply:
		if res.err != nil {
			return nil, fmt.Errorf("native: call %s on %s/%s: %w", m.Name, to.Spec, to.Key, res.err)
		}
		return res.value, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("native: call %s on %s/%s: %w", m.Name, to.Spec, to.Key, ctx.Err())
	}
}

// Send queues the named handler on the actor at to and returns before the handler runs.
// It refuses a handler with a result, whose caller must use Call.
// It waits for room in a full inbox until ctx ends.
func (s *ActorSystem) Send(ctx context.Context, to actorsys.ActorAddress, m actorsys.Message) error {
	spec, mode, err := s.handlerAt(to, m.Name)
	if err != nil {
		return err
	}
	if mode != actor.DispatchSend {
		return fmt.Errorf("native: send %s to %s/%s: the handler returns a result, so its caller must use Call", m.Name, to.Spec, to.Key)
	}
	p, err := s.started(ctx, to, spec)
	if err != nil {
		return err
	}
	select {
	case p.inbox <- request{Message: m, reply: nil}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("native: send %s to %s/%s: %w", m.Name, to.Spec, to.Key, ctx.Err())
	}
}

// inboxSize bounds the waiting calls of one actor; callers of a full actor wait for room.
const inboxSize = 64

// process is one actor: its handlers run in turn on the goroutine that reads inbox.
type process struct {
	ready chan struct{} // closed when the factory has ended
	err   error         //exhaustruct:optional the factory's failure; set before ready closes
	inbox chan request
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

// handlerAt returns the spec of to and how a caller reaches its named handler.
func (s *ActorSystem) handlerAt(to actorsys.ActorAddress, method string) (actor.Spec, actor.DispatchMode, error) {
	s.mu.Lock()
	spec, ok := s.specs[to.Spec]
	s.mu.Unlock()
	if !ok {
		return actor.Spec{}, actor.DispatchNone, fmt.Errorf("native: no actor spec %s", to.Spec)
	}
	mode := spec.DispatchMode(method)
	if mode == actor.DispatchNone {
		return actor.Spec{}, actor.DispatchNone, fmt.Errorf("native: actor spec %s has no handler %s", to.Spec, method)
	}
	return spec, mode, nil
}

// started returns the actor at to, which the first call for the address creates by the spec's factory.
// It waits for the factory until ctx ends.
func (s *ActorSystem) started(ctx context.Context, to actorsys.ActorAddress, spec actor.Spec) (*process, error) {
	s.mu.Lock()
	p, ok := s.actors[to]
	if !ok {
		p = &process{ready: make(chan struct{}), inbox: make(chan request, inboxSize)}
		s.actors[to] = p
		safe.Go(func() error {
			s.run(p, spec, to)
			return nil
		})
	}
	s.mu.Unlock()
	select {
	case <-p.ready:
	case <-ctx.Done():
		return nil, fmt.Errorf("native: start actor %s/%s: %w", to.Spec, to.Key, ctx.Err())
	}
	if p.err != nil {
		return nil, p.err
	}
	return p, nil
}

// run creates the actor by its factory and then runs its handlers in turn, on the actor's own goroutine.
// After a failed factory it removes p, so the next call starts a new actor.
func (s *ActorSystem) run(p *process, spec actor.Spec, to actorsys.ActorAddress) {
	root := new(url.URL)
	root.Path = "/"
	lv := livectx.WithActors(livectx.New(context.Background(), "", root, nil, false), s)
	var dispatch actor.DispatchFn
	var failed error
	panicked := safe.Run(func() error {
		dispatch, failed = spec.New(lv, to.Key)
		return nil
	})
	if err := cmp.Or(panicked, failed); err != nil {
		s.mu.Lock()
		delete(s.actors, to)
		s.mu.Unlock()
		p.err = fmt.Errorf("native: start actor %s/%s: %w", to.Spec, to.Key, err)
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
			log.Printf("native: send %s to %s/%s: %v", req.Name, to.Spec, to.Key, res.err)
		}
	}
}
