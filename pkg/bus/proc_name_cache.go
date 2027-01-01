package bus

import "sync"

// procNameCache is a node's copy of the store's registrations, beside the names that its own processes claim.
// It finds the claims that are out of sync, for the node to sync them.
type procNameCache struct {
	node    string
	mu      sync.Mutex //exhaustruct:optional
	entries map[string]Registration
	// watchedRevision is the revision of the newest change that the watch delivered.
	watchedRevision uint64 //exhaustruct:optional
	localClaims     map[string]map[PID]*localClaim
	// unsyncedClaims differ from the store, also a claim that the process has dropped.
	unsyncedClaims map[claimKey]struct{}
	// claimSyncRequests holds a value while a sync of the unsynced claims is due.
	claimSyncRequests chan struct{}
}

// claimKey identifies the claim of a process on a name, also one that does not exist.
type claimKey struct {
	name    string
	process PID
}

// localClaim records that a process of this node wants a name.
// The node removes its processes' names from the store when they have no such record.
type localClaim struct {
	claimKey

	state         claimState
	registerCalls int // the calls of Register that wait for the store
}

// claimState says how far a process is with its name.
type claimState int

const (
	// unclaimed is the state of a process that never asked for the name, or that no longer wants it.
	unclaimed claimState = iota
	// registering is the state while Register waits for the store.
	registering
	// registered is the state from the store's consent until Unregister or a conflict.
	registered
)

func newProcNameCache(node string) *procNameCache {
	return &procNameCache{
		node:              node,
		entries:           map[string]Registration{},
		localClaims:       map[string]map[PID]*localClaim{},
		unsyncedClaims:    map[claimKey]struct{}{},
		claimSyncRequests: make(chan struct{}, 1),
	}
}

// ProcessAdded implements RegistryWatcher.
func (c *procNameCache) ProcessAdded(r Registration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.observe(r.Name, r.Revision) {
		c.entries[r.Name] = r
		c.compare(r.Name)
	}
}

// ProcessRemoved implements RegistryWatcher.
func (c *procNameCache) ProcessRemoved(name string, revision uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.observe(name, revision) {
		delete(c.entries, name)
		c.compare(name)
	}
}

// lookup returns the process registered under the name, and false for a free name.
func (c *procNameCache) lookup(name string) (process PID, registered bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, known := c.entries[name]
	if !known || c.isLeftover(r) {
		return PID{}, false
	}
	return r.Process, true
}

// startClaim notes that the process asks the store for the name. Each call needs its own settleClaim.
func (c *procNameCache) startClaim(key claimKey) *localClaim {
	c.mu.Lock()
	defer c.mu.Unlock()
	claim := c.localClaims[key.name][key.process]
	if claim == nil {
		claim = &localClaim{claimKey: key, state: registering, registerCalls: 0}
		if c.localClaims[key.name] == nil {
			c.localClaims[key.name] = map[PID]*localClaim{}
		}
		c.localClaims[key.name][key.process] = claim
	}
	claim.registerCalls++
	return claim
}

// settleClaim takes the store's answer to one startClaim: the present registration, or the zero one after an error.
// A refused claim stays while another call waits for the store.
func (c *procNameCache) settleClaim(claim *localClaim, r Registration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	claim.registerCalls--
	isCurrent := c.localClaims[claim.name][claim.process] == claim // false after Unregister
	switch {
	case r.Process == claim.process:
		claim.state = registered
	case isCurrent && claim.state == registering && claim.registerCalls == 0:
		c.remove(claim.claimKey)
	}
	c.update(claim.name, r)
}

// updateEntry takes the registration that the store returned to a claim sync.
func (c *procNameCache) updateEntry(r Registration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.update(r.Name, r)
}

// dropClaim forgets the claim and returns its last state.
func (c *procNameCache) dropClaim(key claimKey) claimState {
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.claimState(key)
	c.remove(key)
	return state
}

// inspect returns the state of the claim and the registration under its name, the zero one for a free name.
func (c *procNameCache) inspect(key claimKey) (claimState, Registration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.claimState(key), c.entries[key.name]
}

// takeUnsyncedClaims returns the keys of the claims to sync, in random order, and forgets them.
func (c *procNameCache) takeUnsyncedClaims() []claimKey {
	c.mu.Lock()
	defer c.mu.Unlock()
	var keys []claimKey
	for key := range c.unsyncedClaims {
		keys = append(keys, key)
	}
	clear(c.unsyncedClaims)
	return keys
}

// postponeClaims keeps claims whose sync failed until the next requestClaimSync.
func (c *procNameCache) postponeClaims(keys ...claimKey) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, key := range keys {
		c.unsyncedClaims[key] = struct{}{}
	}
}

// requestClaimSync makes claimSyncRequests ready, unless it already is.
func (c *procNameCache) requestClaimSync() {
	select {
	case c.claimSyncRequests <- struct{}{}:
	default:
	}
}

// nodes returns the node of each registered process, once.
func (c *procNameCache) nodes() map[string]struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	nodes := map[string]struct{}{}
	for _, r := range c.entries {
		nodes[r.Process.Node] = struct{}{}
	}
	return nodes
}

// registrations returns those of the node's processes, also one whose removal failed.
func (c *procNameCache) registrations(node string) []Registration {
	c.mu.Lock()
	defer c.mu.Unlock()
	var rs []Registration
	for _, r := range c.entries {
		if r.Process.Node == node {
			rs = append(rs, r)
		}
	}
	return rs
}

// observe notes a change from the watch and reports whether it is newer than the name's entry; the caller holds mu.
func (c *procNameCache) observe(name string, revision uint64) (newer bool) {
	c.watchedRevision = revision
	return revision > c.entries[name].Revision
}

// update stores r unless the cache has a newer change, and compares the name's claims with it; the caller holds mu.
func (c *procNameCache) update(name string, r Registration) {
	// The watch can have delivered a change after r.
	if r.Revision > c.watchedRevision && r.Revision > c.entries[name].Revision {
		c.entries[name] = r
	}
	c.compare(name)
}

// compare requests a sync of each claim on the name that differs from its entry; the caller holds mu.
func (c *procNameCache) compare(name string) {
	r, known := c.entries[name]
	for process := range c.localClaims[name] {
		if process != r.Process {
			c.unsyncedClaims[claimKey{name: name, process: process}] = struct{}{}
			c.requestClaimSync()
		}
	}
	if known && c.isLeftover(r) {
		c.unsyncedClaims[claimKey{name: name, process: r.Process}] = struct{}{}
		c.requestClaimSync()
	}
}

// isLeftover reports whether r names a process of the node that does not claim the name; the caller holds mu.
// Its removal failed or is still on the way, or the reply to its Register was lost.
func (c *procNameCache) isLeftover(r Registration) bool {
	return r.Process.Node == c.node && c.claimState(claimKey{name: r.Name, process: r.Process}) == unclaimed
}

// claimState returns the state of the claim; the caller holds mu.
func (c *procNameCache) claimState(key claimKey) claimState {
	if claim := c.localClaims[key.name][key.process]; claim != nil {
		return claim.state
	}
	return unclaimed
}

// remove deletes the claim; the caller holds mu.
func (c *procNameCache) remove(key claimKey) {
	delete(c.localClaims[key.name], key.process)
	if len(c.localClaims[key.name]) == 0 {
		delete(c.localClaims, key.name)
	}
}
