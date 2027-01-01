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

// Add changes the count by delta and returns it.
func (c *Counter) Add(lv bennu.Ctx, delta int) (Count, error) { return c.set(lv, c.count.N+delta), nil }

// Reset sets the count to zero and returns it.
func (c *Counter) Reset(lv bennu.Ctx) (Count, error) { return c.set(lv, 0), nil }

// set stores the count and announces it. Pages that miss it are right again after the next change.
func (c *Counter) set(lv bennu.Ctx, n int) Count {
	c.count.N = n
	if err := (CounterEventsTopic{Name: c.id}).Changed(lv, c.count); err != nil {
		lv.Warn("announce failed", "counter", c.id, "error", err.Error())
	}
	return c.count
}
