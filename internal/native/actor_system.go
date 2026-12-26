package native //nolint:revive // native.go holds the package comment

import (
	"cmp"
	"context"
	"fmt"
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
}

// NewActorSystem returns an actor system without specs and without actors.
func NewActorSystem() *ActorSystem {
	return &ActorSystem{specs: map[string]actor.Spec{}, actors: map[actorsys.ActorAddress]*process{}}
}

// Register makes the spec's actors available to Call; each spec registers once.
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
// It returns the error of ctx when ctx ends before the handler's result.
// After an error of ctx the handler may still run.
func (s *ActorSystem) Call(ctx context.Context, to actorsys.ActorAddress, method string, args []any) (any, error) {
	p, err := s.processAt(to, method)
	if err != nil {
		return nil, err
	}
	req := request{method: method, args: args, reply: make(chan result, 1)}
	select {
	case p.inbox <- req:
	case <-ctx.Done():
		return nil, fmt.Errorf("native: call %s on %s/%s: %w", method, to.Spec, to.Key, ctx.Err())
	}
	select {
	case res := <-req.reply:
		if res.err != nil {
			return nil, fmt.Errorf("native: call %s on %s/%s: %w", method, to.Spec, to.Key, res.err)
		}
		return res.value, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("native: call %s on %s/%s: %w", method, to.Spec, to.Key, ctx.Err())
	}
}

// inboxSize bounds the waiting calls of one actor; callers of a full actor wait for room.
const inboxSize = 64

// process is one actor: its handlers run in turn on the goroutine that reads inbox.
type process struct {
	start sync.Once //exhaustruct:optional
	err   error     //exhaustruct:optional the factory's failure
	inbox chan request
}

// request is one call waiting for its actor.
type request struct {
	method string
	args   []any
	reply  chan result // buffered, so the actor never waits for a caller that left
}

// result is a handler's reply and error.
type result struct {
	value any
	err   error
}

// processAt returns the started actor at to, after a check that its spec has the handler.
func (s *ActorSystem) processAt(to actorsys.ActorAddress, method string) (*process, error) {
	s.mu.Lock()
	spec, ok := s.specs[to.Spec]
	if !ok {
		s.mu.Unlock()
		return nil, fmt.Errorf("native: no actor spec %s", to.Spec)
	}
	if spec.DispatchMode(method) == actor.DispatchNone {
		s.mu.Unlock()
		return nil, fmt.Errorf("native: actor spec %s has no handler %s", to.Spec, method)
	}
	p, ok := s.actors[to]
	if !ok {
		p = &process{inbox: make(chan request, inboxSize)}
		s.actors[to] = p
	}
	s.mu.Unlock()
	// The factory runs outside the system's lock, once for all callers that wait here.
	p.start.Do(func() { p.err = s.run(p, spec, to) })
	if p.err != nil {
		return nil, p.err
	}
	return p, nil
}

// run creates the actor by its factory and starts its goroutine.
// After a failed factory it removes p, so the next call starts a new actor.
func (s *ActorSystem) run(p *process, spec actor.Spec, to actorsys.ActorAddress) error {
	root := new(url.URL)
	root.Path = "/"
	lv := livectx.New(context.Background(), "", root, nil, false)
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
		return fmt.Errorf("native: start actor %s/%s: %w", to.Spec, to.Key, err)
	}
	safe.Go(func() error {
		for req := range p.inbox {
			var res result
			// A panic becomes the error of its own call; the actor goes on.
			res.err = safe.Run(func() (err error) {
				res.value, err = dispatch(lv, req.method, req.args)
				return err
			})
			req.reply <- res
		}
		return nil
	})
	return nil
}
