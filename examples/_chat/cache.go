package main

import (
	"sync"
	"time"
)

// cache is an in-memory key-value store whose entries expire. It is safe
// for concurrent use.
type cache[K comparable, V any] struct {
	mu      sync.Mutex
	entries map[K]*entry[V]
}

type entry[V any] struct {
	value V
	timer *time.Timer // removes the entry when it expires
}

func newCache[K comparable, V any]() *cache[K, V] {
	return &cache[K, V]{entries: map[K]*entry[V]{}}
}

// Get returns the value stored under key, and whether there is one.
func (c *cache[K, V]) Get(key K) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		var zero V
		return zero, false
	}
	return e.value, true
}

// Set stores value under key for ttl, replacing any earlier value.
func (c *cache[K, V]) Set(key K, value V, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.entries[key]; ok {
		old.timer.Stop()
	}
	e := &entry[V]{value: value}
	e.timer = time.AfterFunc(ttl, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		// A timer that fired just before a Set stopped it finds the new entry.
		if c.entries[key] == e {
			delete(c.entries, key)
		}
	})
	c.entries[key] = e
}
