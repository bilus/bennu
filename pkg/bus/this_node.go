package bus

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/bilus/bennu/internal/mailbox"
)

// storeTimeout bounds the wait of one operation for the store.
const storeTimeout = 5 * time.Second

// thisNode is the node that the registry runs on, between Join and leave.
type thisNode struct {
	node        string
	store       RegistryStore
	names       *procNameCache
	nodes       *memberNodeCache
	stopWatch   func()
	stopRenewal func()
	stopSweeps  func()
}

// startThisNode adds the node to the store and starts its renewal, the watch and the sweeps.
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
	nodes := &memberNodeCache{node: node, nodes: map[string]struct{}{}, removedNodes: mailbox.New[string](), renewalRequests: make(chan struct{}, 1)}
	stopWatch, err := store.Watch(cacheWatcher{procNameCache: names, memberNodeCache: nodes})
	if err != nil {
		return nil, errors.Join(err, store.RemoveNode(ctx, node))
	}
	for other := range names.nodes() {
		if !nodes.has(other) {
			nodes.removedNodes.Put(other) // it died before this node joined
		}
	}
	n := &thisNode{
		node:        node,
		store:       store,
		names:       names,
		nodes:       nodes,
		stopWatch:   stopWatch,
		stopRenewal: nil,
		stopSweeps:  nil,
	}
	n.stopRenewal = n.startRenewal(refresh)
	n.stopSweeps = n.startSweeps()
	return n, nil
}

// leave frees the names of the node's processes and removes the node from the store.
func (n *thisNode) leave() {
	n.stopRenewal()
	n.stopSweeps()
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

// lookupProcess returns the process registered under the name, and false when its node no longer runs.
func (n *thisNode) lookupProcess(ctx context.Context, name string) (PID, bool, error) {
	process, registered := n.names.lookup(name)
	if !registered {
		return PID{}, false, nil
	}
	if running, err := n.isRunning(ctx, process.Node); err != nil || !running {
		return PID{}, false, err
	}
	return process, true, nil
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
	registration, err := n.addProcess(ctx, name, pid)
	if err != nil {
		return PID{}, err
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

// isRunning reports whether the node is in the store.
func (n *thisNode) isRunning(ctx context.Context, node string) (bool, error) {
	if n.nodes.has(node) {
		return true, nil
	}
	// The first name of a new node can arrive before the node itself.
	ctx, cancel := context.WithTimeout(ctx, storeTimeout)
	defer cancel()
	return n.store.HasNode(ctx, node) //nolint:wrapcheck // the caller names the operation
}

// addProcess registers the process under a free name or under the name of a node that no longer runs.
// It returns the present registration for another name.
func (n *thisNode) addProcess(ctx context.Context, name string, process PID) (Registration, error) {
	for {
		registration, added, err := n.store.AddProcess(ctx, name, process)
		if err != nil || added {
			return registration, err //nolint:wrapcheck // Register names the operation
		}
		if running, err := n.isRunning(ctx, registration.Process.Node); err != nil || running {
			return registration, err
		}
		replacement, replaced, err := n.store.ReplaceProcess(ctx, registration, process)
		if err != nil || replaced {
			return replacement, err //nolint:wrapcheck // Register names the operation
		}
		// Another node has taken or removed the name in the meantime.
	}
}

// startSweeps removes the names of each node that the watch reports as removed; stop interrupts it.
func (n *thisNode) startSweeps() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		for {
			node, open := n.nodes.removedNodes.Take(ctx.Done())
			if !open {
				return
			}
			if err := n.sweep(ctx, node); err != nil && ctx.Err() == nil {
				log.Printf("bus: the names of the dead node %s stay in the registry until a process takes them: %v", node, err)
			}
		}
	}()
	return func() {
		cancel()
		<-ended
	}
}

// sweep removes the names of a dead node from the store. Every node of the cluster does so at once,
// and a removal of an absent registration changes nothing.
func (n *thisNode) sweep(ctx context.Context, node string) error {
	if running, err := n.isRunning(ctx, node); err != nil || running {
		return err
	}
	for _, r := range n.names.registrations(node) {
		if err := n.removeProcess(ctx, r); err != nil {
			return fmt.Errorf("remove %q: %w", r.Name, err)
		}
	}
	return nil
}

func (n *thisNode) removeProcess(ctx context.Context, r Registration) error {
	ctx, cancel := context.WithTimeout(ctx, storeTimeout)
	defer cancel()
	return n.store.RemoveProcess(ctx, r) //nolint:wrapcheck // sweep names the operation
}

// startRenewal renews the node at each interval, and at once when its record has expired.
// Stop waits for a renewal that runs.
func (n *thisNode) startRenewal(every time.Duration) (stop func()) {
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
			case <-n.nodes.renewalRequests:
			}
			n.renew()
		}
	}()
	return func() {
		close(stopped)
		<-ended
	}
}

// renew extends the node's record.
func (n *thisNode) renew() {
	ctx, cancel := newStoreContext(context.Background())
	defer cancel()
	if err := n.store.RenewNode(ctx, n.node); err != nil {
		log.Printf("bus: renew the node %s in the registry: %v", n.node, err)
	}
}

// newStoreContext returns a context for one operation on the store, which goes on when ctx ends.
func newStoreContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
}
