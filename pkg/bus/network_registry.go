package bus

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// RegistryOption configures a registry of NetworkRegistry.
type RegistryOption func(*networkRegistry)

// NetworkRegistry returns a registry that shares names between the nodes that use the store.
//
// Each node has its own registry over the same store, and a second Join
// returns an error until leave. Whereis can miss a new name of another node
// for a moment, until the store's watch reports it. The names of a node that
// crashed are free once the store's NodeTTL has passed.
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
	// node is nil before Join and after leave.
	node *thisNode //exhaustruct:optional
}

func (r *networkRegistry) Join(node string, onConflict func(NameConflict)) (func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, err := r.join(node, onConflict)
	if err != nil {
		return nil, fmt.Errorf("bus: join the registry as %q: %w", node, err)
	}
	r.node = n
	return func() {
		n.stopClaimSync() // before the lock, since onConflict can call the registry
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.node == n {
			r.node = nil
			n.leave()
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

func (r *networkRegistry) Whereis(ctx context.Context, name string) (PID, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.node == nil {
		return PID{}, false, fmt.Errorf("bus: whereis %q: %w", name, errNotJoined)
	}
	process, registered, err := r.node.lookupProcess(ctx, name)
	if err != nil {
		return PID{}, false, fmt.Errorf("bus: whereis %q: %w", name, err)
	}
	return process, registered, nil
}

func (r *networkRegistry) Unregister(name string, pid PID) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.node == nil {
		return nil // leave has freed the names
	}
	if err := r.node.unregisterProcess(name, pid); err != nil {
		return fmt.Errorf("bus: unregister %q: %w", name, err)
	}
	return nil
}

// join starts the node, unless another one uses the registry or the store would expire it.
func (r *networkRegistry) join(node string, onConflict func(NameConflict)) (*thisNode, error) {
	switch {
	case r.node != nil:
		return nil, errAlreadyJoined
	case node == "":
		return nil, errNoName
	case r.refresh <= 0:
		return nil, errRefresh
	case r.refresh >= r.store.NodeTTL():
		return nil, fmt.Errorf("%w: it refreshes every %v and expires after %v", errLateRefresh, r.refresh, r.store.NodeTTL())
	}
	return startThisNode(r.store, node, r.refresh, onConflict)
}

// register gives the process a free name, or returns the one that has the name.
func (r *networkRegistry) register(ctx context.Context, name string, pid PID) (PID, error) {
	switch {
	case name == "":
		return PID{}, errNoName
	case pid.IsZero():
		return PID{}, errNoOwner
	case r.node == nil:
		return PID{}, errNotJoined
	}
	return r.node.registerProcess(ctx, name, pid)
}
