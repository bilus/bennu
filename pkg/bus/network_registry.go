package bus

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"
)

// RegistryOption configures a registry of NetworkRegistry.
type RegistryOption func(*networkRegistry)

// NetworkRegistry returns a registry that shares names between the nodes that use the store.
//
// Each node has its own registry over the same store, and a second Join
// returns an error until leave. Whereis can miss a new name of another node
// for a moment, until the store's watch reports it.
func NetworkRegistry(store RegistryStore, opts ...RegistryOption) Registry {
	r := &networkRegistry{store: store, refresh: defaultRefresh}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// WithRefresh sets how often a node renews its record in the store; the default is 5 seconds.
// Join returns an error unless it is shorter than the store's NodeTTL.
func WithRefresh(every time.Duration) RegistryOption {
	return func(r *networkRegistry) { r.refresh = every }
}

// defaultRefresh is the time between two renewals of a node.
const defaultRefresh = 5 * time.Second

// storeTimeout bounds the wait of one operation for the store.
const storeTimeout = 5 * time.Second

var (
	errNotJoined     = errors.New("no node has joined the registry")
	errAlreadyJoined = errors.New("a node has already joined the registry")
	errNodeTaken     = errors.New("another node has this name")
	errOtherNode     = errors.New("the process belongs to another node")
	errRefresh       = errors.New("the time between two refreshes must be positive")
	errLateRefresh   = errors.New("the node would expire between two refreshes")
)

// networkRegistry gives a name to the process that the store registered first.
type networkRegistry struct {
	store   RegistryStore
	refresh time.Duration
	// mu is locked by Join and leave, and shared by an operation until its end,
	// so no name is written after leave.
	mu sync.RWMutex //exhaustruct:optional
	// member is the node that uses the registry; nil before Join and after leave.
	member *member //exhaustruct:optional
}

func (r *networkRegistry) Join(node string, _ func(NameConflict)) (func(), error) {
	// TODO(bilus): Report the names that the node lost while it was cut off from the store.
	r.mu.Lock()
	defer r.mu.Unlock()
	m, err := r.join(node)
	if err != nil {
		return nil, fmt.Errorf("bus: join the registry as %q: %w", node, err)
	}
	r.member = m
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.member == m {
			r.member = nil
			m.leave()
		}
	}, nil
}

func (r *networkRegistry) Register(ctx context.Context, name string, pid PID) (PID, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	process, err := r.register(ctx, name, pid)
	if err != nil {
		return PID{}, fmt.Errorf("bus: register %v as %q: %w", pid, name, err)
	}
	return process, nil
}

func (r *networkRegistry) Whereis(_ context.Context, name string) (PID, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.member == nil {
		return PID{}, false, fmt.Errorf("bus: whereis %q: %w", name, errNotJoined)
	}
	process, registered := r.member.cache.lookup(name)
	return process, registered, nil
}

func (r *networkRegistry) Unregister(name string, pid PID) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.member == nil {
		return nil // leave has freed the names
	}
	registration, registered := r.member.cache.release(name, pid)
	if !registered {
		return nil
	}
	ctx, cancel := newStoreContext(context.Background())
	defer cancel()
	// TODO(bilus): Repeat a failed removal once the store answers again.
	if err := r.store.RemoveProcess(ctx, registration); err != nil {
		return fmt.Errorf("bus: unregister %q: %w", name, err)
	}
	return nil
}

// join adds the node to the store and starts its renewal and the watch.
func (r *networkRegistry) join(node string) (*member, error) {
	switch {
	case r.member != nil:
		return nil, errAlreadyJoined
	case node == "":
		return nil, errNoName
	case r.refresh <= 0:
		return nil, errRefresh
	case r.refresh >= r.store.NodeTTL():
		return nil, fmt.Errorf("%w: it refreshes every %v and expires after %v", errLateRefresh, r.refresh, r.store.NodeTTL())
	}
	ctx, cancel := newStoreContext(context.Background())
	defer cancel()
	if taken, err := r.store.HasNode(ctx, node); err != nil || taken {
		if err == nil {
			err = errNodeTaken
		}
		return nil, err
	}
	if err := r.store.RenewNode(ctx, node); err != nil {
		return nil, err //nolint:wrapcheck // Join names the operation
	}
	cache := &procNameCache{entries: map[string]cachedProcName{}}
	stopWatch, err := r.store.Watch(cache)
	if err != nil {
		return nil, errors.Join(err, r.store.RemoveNode(ctx, node))
	}
	return &member{
		node:        node,
		store:       r.store,
		cache:       cache,
		stopWatch:   stopWatch,
		stopRenewal: startRenewal(r.store, node, r.refresh),
	}, nil
}

// register adds the process to the store, or returns the one that has the name.
func (r *networkRegistry) register(ctx context.Context, name string, pid PID) (PID, error) {
	switch {
	case name == "":
		return PID{}, errNoName
	case pid.IsZero():
		return PID{}, errNoOwner
	case r.member == nil:
		return PID{}, errNotJoined
	case pid.Node != r.member.node:
		return PID{}, errOtherNode
	}
	if err := ctx.Err(); err != nil {
		return PID{}, err //nolint:wrapcheck // Register names the operation
	}
	// A caller that gives up inside AddProcess could leave the name with a process that never starts.
	ctx, cancel := newStoreContext(ctx)
	defer cancel()
	// TODO(bilus): Take over the name of a node that no longer runs.
	registration, _, err := r.store.AddProcess(ctx, name, pid)
	if err != nil {
		return PID{}, err //nolint:wrapcheck // Register names the operation
	}
	r.member.cache.record(registration)
	return registration.Process, nil
}

// member is a registry's node between Join and leave.
type member struct {
	node        string
	store       RegistryStore
	cache       *procNameCache
	stopWatch   func()
	stopRenewal func()
}

// leave frees the names of the node's processes and removes the node from the store.
func (m *member) leave() {
	m.stopRenewal()
	ctx, cancel := newStoreContext(context.Background())
	defer cancel()
	var errs []error
	for _, registration := range m.cache.registrations(m.node) {
		errs = append(errs, m.store.RemoveProcess(ctx, registration))
	}
	m.stopWatch()
	// NOTE: The node goes last, so no other node takes these names for those of a dead node.
	errs = append(errs, m.store.RemoveNode(ctx, m.node))
	if err := errors.Join(errs...); err != nil {
		log.Printf("bus: the node %s leaves names in the registry: %v", m.node, err)
	}
}

// startRenewal renews the node at each interval; stop waits for a renewal that runs.
func startRenewal(store RegistryStore, node string, every time.Duration) (stop func()) {
	stopped, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-stopped:
				return
			case <-ticker.C:
			}
			ctx, cancel := newStoreContext(context.Background())
			if err := store.RenewNode(ctx, node); err != nil {
				log.Printf("bus: renew the node %s in the registry: %v", node, err)
			}
			cancel()
		}
	}()
	return func() {
		close(stopped)
		<-ended
	}
}

// newStoreContext returns a context for one operation on the store, which goes on when ctx ends.
func newStoreContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
}
