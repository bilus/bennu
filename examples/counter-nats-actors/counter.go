package main

import "github.com/bilus/bennu"

// Count is a counter's value with the replica that runs the counter.
type Count struct {
	N     int
	Owner string
}

// Counter owns the count of one id. One such actor runs per id in the whole cluster, under the id as its name.
type Counter struct {
	bennu.Actor //exhaustruct:optional

	id    string // names the counter's topic
	count Count
}

// CounterEvents tells the pages of a counter, on every replica, about its changes.
type CounterEvents interface {
	bennu.Topic
	Changed(lv bennu.Ctx, count Count)
}

// Get returns the count.
func (c *Counter) Get(bennu.Ctx) (Count, error) { return c.count, nil }

// Add changes the count by delta.
func (c *Counter) Add(lv bennu.Ctx, delta int) error { return c.set(lv, c.count.N+delta) }

// Reset sets the count to zero.
func (c *Counter) Reset(lv bennu.Ctx) error { return c.set(lv, 0) }

// set stores the count and sends it to the counter's pages.
func (c *Counter) set(lv bennu.Ctx, n int) error {
	c.count.N = n
	return CounterEventsTopic{Name: c.id}.Changed(lv, c.count)
}
