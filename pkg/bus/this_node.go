package bus

import (
	"context"
	"errors"
	"log"
	"time"
)

// storeTimeout bounds the wait of one operation for the store.
const storeTimeout = 5 * time.Second

// thisNode is the node that the registry runs on, between Join and leave.
type thisNode struct {
	node        string
	store       RegistryStore
	names       *procNameCache
	stopWatch   func()
	stopRenewal func()
}

// startThisNode adds the node to the store and starts its renewal and the watch.
func startThisNode(store RegistryStore, node string, refresh time.Duration) (*thisNode, error) {
	ctx, cancel := newStoreContext(context.Background())
	defer cancel()
	if taken, err := store.HasNode(ctx, node); err != nil || taken {
		if err == nil {
			err = errNodeTaken
		}
		return nil, err
	}
	if err := store.RenewNode(ctx, node); err != nil {
		return nil, err //nolint:wrapcheck // Join names the operation
	}
	names := &procNameCache{entries: map[string]cachedProcName{}}
	stopWatch, err := store.Watch(names)
	if err != nil {
		return nil, errors.Join(err, store.RemoveNode(ctx, node))
	}
	return &thisNode{
		node:        node,
		store:       store,
		names:       names,
		stopWatch:   stopWatch,
		stopRenewal: startRenewal(store, node, refresh),
	}, nil
}

// leave frees the names of the node's processes and removes the node from the store.
func (n *thisNode) leave() {
	n.stopRenewal()
	ctx, cancel := newStoreContext(context.Background())
	defer cancel()
	var errs []error
	for _, registration := range n.names.registrations(n.node) {
		errs = append(errs, n.store.RemoveProcess(ctx, registration))
	}
	n.stopWatch()
	// NOTE: The node goes last, so no other node takes these names for those of a dead node.
	errs = append(errs, n.store.RemoveNode(ctx, n.node))
	if err := errors.Join(errs...); err != nil {
		log.Printf("bus: the node %s leaves names in the registry: %v", n.node, err)
	}
}

// lookupProcess returns the process registered under the name, and false for a free name.
func (n *thisNode) lookupProcess(name string) (process PID, registered bool) {
	return n.names.lookup(name)
}

// registerProcess gives the node's process a free name, or returns the one that has the name.
func (n *thisNode) registerProcess(ctx context.Context, name string, pid PID) (PID, error) {
	if pid.Node != n.node {
		return PID{}, errOtherNode
	}
	if err := ctx.Err(); err != nil {
		return PID{}, err //nolint:wrapcheck // Register names the operation
	}
	// A caller that gives up inside a write could leave the name with a process that never starts.
	ctx, cancel := newStoreContext(ctx)
	defer cancel()
	// TODO(bilus): Take over the name of a node that no longer runs.
	registration, _, err := n.store.AddProcess(ctx, name, pid)
	if err != nil {
		return PID{}, err //nolint:wrapcheck // Register names the operation
	}
	n.names.record(registration)
	return registration.Process, nil
}

// unregisterProcess frees the name, and changes nothing when pid is not registered under it.
func (n *thisNode) unregisterProcess(name string, pid PID) error {
	registration, registered := n.names.release(name, pid)
	if !registered {
		return nil
	}
	ctx, cancel := newStoreContext(context.Background())
	defer cancel()
	// TODO(bilus): Repeat a failed removal once the store answers again.
	return n.store.RemoveProcess(ctx, registration) //nolint:wrapcheck // Unregister names the operation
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
