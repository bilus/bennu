package main

import "github.com/bilus/bennu"

// Counter owns one count, so a page that opens again shows the count it left.
// One actor runs per id, under the name "counter/" and the id.
type Counter struct {
	bennu.Actor //exhaustruct:optional

	id string // names the counter's topic
	n  int    //exhaustruct:optional
}

// CounterEvents tells the open pages of a counter about its changes.
type CounterEvents interface {
	bennu.Topic
	Changed(lv bennu.Ctx, n int)
}

// Get returns the count.
func (c *Counter) Get(bennu.Ctx) (int, error) { return c.n, nil }

// Add changes the count by delta and returns it.
func (c *Counter) Add(lv bennu.Ctx, delta int) (int, error) { return c.set(lv, c.n+delta) }

// Reset sets the count to zero and returns it.
func (c *Counter) Reset(lv bennu.Ctx) (int, error) { return c.set(lv, 0) }

// set stores the count and sends it to the counter's pages.
func (c *Counter) set(lv bennu.Ctx, n int) (int, error) {
	c.n = n
	return n, CounterEventsTopic{Name: c.id}.Changed(lv, n)
}
