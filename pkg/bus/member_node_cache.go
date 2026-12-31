package bus

import (
	"sync"

	"github.com/bilus/bennu/internal/mailbox"
)

// cacheWatcher keeps both copies of the store up to date.
type cacheWatcher struct {
	*procNameCache
	*memberNodeCache
}

// memberNodeCache is a node's copy of the names of all nodes in the store.
type memberNodeCache struct {
	node  string
	mu    sync.Mutex //exhaustruct:optional
	nodes map[string]struct{}
	// removedNodes queues the nodes whose names can be left in the store.
	removedNodes *mailbox.Mailbox[string]
}

// NodeAdded implements RegistryWatcher.
func (c *memberNodeCache) NodeAdded(node string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nodes[node] = struct{}{}
}

// NodeRemoved implements RegistryWatcher.
func (c *memberNodeCache) NodeRemoved(node string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.nodes, node)
	c.removedNodes.Put(node)
}

// has reports whether the node runs, as far as the watch has told; the cache's own node always does.
func (c *memberNodeCache) has(node string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, known := c.nodes[node]
	return known || node == c.node
}
