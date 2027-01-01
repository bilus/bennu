package bus

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/bilus/bennu/internal/mailbox"
	"github.com/bilus/bennu/internal/safe"
)

// storeTimeout bounds the wait of one operation for the store.
const storeTimeout = 5 * time.Second

// thisNode is the node that the registry runs on, between Join and leave.
type thisNode struct {
	node          string
	store         RegistryStore
	names         *procNameCache
	nodes         *memberNodeCache
	onConflict    func(NameConflict)
	stopWatch     func()
	stopRenewal   func()
	stopSweeps    func()
	stopClaimSync func()
}

// startThisNode adds the node to the store and starts its renewal, the watch, the sweeps and the sync of claims.
func startThisNode(store RegistryStore, node string, refresh time.Duration, onConflict func(NameConflict)) (*thisNode, error) {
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
	names := newProcNameCache(node)
	nodes := &memberNodeCache{node: node, nodes: map[string]struct{}{}, removedNodes: mailbox.New[string](), renewalRequests: make(chan struct{}, 1)}
	stopWatch, err := store.Watch(cacheWatcher{procNameCache: names, memberNodeCache: nodes})
	if err != nil {
		return nil, errors.Join(err, removeNode(store, node))
	}
	for other := range names.nodes() {
		if !nodes.has(other) {
			nodes.removedNodes.Put(other) // it died before this node joined
		}
	}
	n := &thisNode{
		node:          node,
		store:         store,
		names:         names,
		nodes:         nodes,
		onConflict:    onConflict,
		stopWatch:     stopWatch,
		stopRenewal:   nil,
		stopSweeps:    nil,
		stopClaimSync: nil,
	}
	n.stopRenewal = n.startRenewal(refresh)
	n.stopSweeps = n.startSweeps()
	n.stopClaimSync = n.startClaimSync()
	return n, nil
}

// leave frees the names of the node's processes and removes the node from the store.
func (n *thisNode) leave() {
	n.stopRenewal()
	n.stopSweeps()
	n.stopClaimSync()
	ctx, cancel := newStoreContext(context.Background())
	defer cancel()
	var errs []error
	for _, registration := range n.names.registrations(n.node) {
		errs = append(errs, n.store.RemoveProcess(ctx, registration))
	}
	n.stopWatch()
	// NOTE: The node goes last, so no other node takes these names for those of a dead node.
	errs = append(errs, removeNode(n.store, n.node))
	if err := errors.Join(errs...); err != nil {
		log.Printf("bus: the node %s leaves names in the registry: %v", n.node, err)
	}
}

// removeNode removes the node from the store, with a time limit of its own.
// Without the node, the other nodes remove the names that it still has.
func removeNode(store RegistryStore, node string) error {
	ctx, cancel := newStoreContext(context.Background())
	defer cancel()
	return store.RemoveNode(ctx, node) //nolint:wrapcheck // the callers name the operation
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
	claim := nameClaim{name: name, process: pid}
	n.names.startClaim(claim)
	registration, err := n.addProcess(ctx, name, pid)
	if err != nil {
		var noRegistration Registration
		n.names.settleClaim(claim, noRegistration)
		return PID{}, err
	}
	n.names.settleClaim(claim, registration)
	return registration.Process, nil
}

// unregisterProcess frees the name, and changes nothing when pid is not registered under it.
func (n *thisNode) unregisterProcess(name string, pid PID) error {
	claim := nameClaim{name: name, process: pid}
	if n.names.dropClaim(claim) == unclaimed {
		return nil
	}
	_, registration := n.names.inspect(claim)
	if registration.Process != pid {
		return nil
	}
	ctx, cancel := newStoreContext(context.Background())
	defer cancel()
	err := n.store.RemoveProcess(ctx, registration)
	if err != nil {
		n.names.postponeClaims(claim)
	}
	return err //nolint:wrapcheck // Unregister names the operation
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
	stopped := startLoop(func() {
		for {
			node, open := n.nodes.removedNodes.Take(ctx.Done())
			if !open {
				return
			}
			err := safe.Run(func() error { return n.sweep(ctx, node) })
			if err != nil && ctx.Err() == nil {
				log.Printf("bus: the names of the dead node %s stay in the registry until a process takes them: %v", node, err)
			}
		}
	})
	return func() {
		cancel()
		<-stopped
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

// startClaimSync syncs the unsynced claims whenever that is due; stop waits for a sync that runs.
func (n *thisNode) startClaimSync() (stop func()) {
	stopping := make(chan struct{})
	stopped := startLoop(func() {
		for {
			select {
			case <-stopping:
				return
			case <-n.names.claimSyncRequests:
				n.syncClaims(stopping)
			}
		}
	})
	return sync.OnceFunc(func() {
		close(stopping)
		<-stopped
	})
}

// syncClaims syncs each unsynced claim in turn. After a failure it leaves the rest to the next renewal of the node,
// since a store that does not answer would hold up each of them.
func (n *thisNode) syncClaims(stopping <-chan struct{}) {
	claims := n.names.takeUnsyncedClaims()
	for i, claim := range claims {
		select {
		case <-stopping:
			return
		default:
		}
		if err := safe.Run(func() error { return n.syncClaim(claim) }); err != nil {
			n.names.postponeClaims(claims[i:]...)
			log.Printf("bus: the node %s syncs %d names with the registry later: %v", n.node, len(claims)-i, err)
			return
		}
	}
}

// syncClaim brings the store and the claim of a process into agreement. It registers a lost name again,
// reports a name that another process has, and removes a name that the process does not claim.
func (n *thisNode) syncClaim(claim nameClaim) error {
	ctx, cancel := newStoreContext(context.Background())
	defer cancel()
	state, registration := n.names.inspect(claim)
	switch {
	case state == unclaimed && registration.Process == claim.process:
		if err := n.store.RemoveProcess(ctx, registration); err != nil {
			return fmt.Errorf("remove %q: %w", claim.name, err)
		}
	case state == registered && registration.Process != claim.process:
		r, err := n.addProcess(ctx, claim.name, claim.process)
		if err != nil {
			return fmt.Errorf("register %v as %q again: %w", claim.process, claim.name, err)
		}
		if r.Process != claim.process && n.names.dropClaim(claim) == registered {
			n.onConflict(NameConflict{Name: claim.name, Loser: claim.process, Winner: r.Process})
		}
		n.names.settleClaim(claim, r)
	}
	return nil
}

// startRenewal renews the node at each interval, and at once when its record has expired.
// Stop waits for a renewal that runs.
func (n *thisNode) startRenewal(every time.Duration) (stop func()) {
	stopping := make(chan struct{})
	stopped := startLoop(func() {
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-stopping:
				return
			case <-ticker.C:
			case <-n.nodes.renewalRequests:
			}
			n.renew()
		}
	})
	return func() {
		close(stopping)
		<-stopped
	}
}

// renew extends the node's record. The store answers then, so the failed claims can be synced again.
func (n *thisNode) renew() {
	ctx, cancel := newStoreContext(context.Background())
	defer cancel()
	if err := safe.Run(func() error { return n.store.RenewNode(ctx, n.node) }); err != nil {
		log.Printf("bus: renew the node %s in the registry: %v", n.node, err)
		return
	}
	n.names.requestClaimSync()
}

// startLoop runs the loop in a goroutine and logs its panic. The channel closes when the loop ends.
func startLoop(loop func()) <-chan struct{} {
	done := make(chan struct{})
	safe.Go(func() error {
		defer close(done)
		err := safe.Run(func() error {
			loop()
			return nil
		})
		if err != nil {
			log.Printf("bus: a loop of the registry ended: %v", err)
		}
		return nil
	})
	return done
}

// newStoreContext returns a context for one operation on the store, which goes on when ctx ends.
func newStoreContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
}
