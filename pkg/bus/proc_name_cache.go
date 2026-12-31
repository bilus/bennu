package bus

import "sync"

// procNameCache is a node's copy of the store's registrations.
type procNameCache struct {
	mu      sync.Mutex //exhaustruct:optional
	entries map[string]cachedProcName
	// watchedRevision is the revision of the newest change that the watch delivered.
	watchedRevision uint64 //exhaustruct:optional
}

// cachedProcName is the registration of one name.
type cachedProcName struct {
	registration Registration
	// released marks a name that Unregister freed. The entry stays until the watch
	// delivers the removal; without it, an older change would add the process again.
	released bool
}

// ProcessAdded implements RegistryWatcher.
func (c *procNameCache) ProcessAdded(r Registration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.observe(r.Name, r.Revision) {
		c.entries[r.Name] = cachedProcName{registration: r, released: false}
	}
}

// ProcessRemoved implements RegistryWatcher.
func (c *procNameCache) ProcessRemoved(name string, revision uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.observe(name, revision) {
		delete(c.entries, name)
	}
}

// observe notes a change from the watch and reports whether it is newer than the name's entry; the caller holds mu.
func (c *procNameCache) observe(name string, revision uint64) (newer bool) {
	c.watchedRevision = revision
	return revision > c.entries[name].registration.Revision
}

// record takes a registration that an operation returned, unless the watch has already delivered a change after it.
func (c *procNameCache) record(r Registration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r.Revision > c.watchedRevision && r.Revision > c.entries[r.Name].registration.Revision {
		c.entries[r.Name] = cachedProcName{registration: r, released: false}
	}
}

// lookup returns the process registered under the name, and false for a free name.
func (c *procNameCache) lookup(name string) (process PID, registered bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, known := c.entries[name]
	if !known || e.released {
		return PID{}, false
	}
	return e.registration.Process, true
}

// release hides the name and returns its registration, and false when pid is not registered under it.
func (c *procNameCache) release(name string, pid PID) (r Registration, registered bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, known := c.entries[name]
	if !known || e.released || e.registration.Process != pid {
		return r, false
	}
	e.released = true
	c.entries[name] = e
	return e.registration, true
}

// nodes returns the node of each registered process, once.
func (c *procNameCache) nodes() map[string]struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	nodes := map[string]struct{}{}
	for _, e := range c.entries {
		nodes[e.registration.Process.Node] = struct{}{}
	}
	return nodes
}

// registrations returns those of the node's processes, also one whose removal failed.
func (c *procNameCache) registrations(node string) []Registration {
	c.mu.Lock()
	defer c.mu.Unlock()
	var rs []Registration
	for _, e := range c.entries {
		if e.registration.Process.Node == node {
			rs = append(rs, e.registration)
		}
	}
	return rs
}
