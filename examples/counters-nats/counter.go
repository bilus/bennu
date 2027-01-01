package main

import "github.com/bilus/bennu"

// Count is a counter's value with the number of changes that led to it.
// The replicas of a counter agree on the count with the highest Version.
type Count struct {
	N       int
	Version int
}

// Counter owns one replica's copy of a count, so a page that opens again shows the count it left.
type Counter struct {
	bennu.Actor //exhaustruct:optional

	id    string // names the counter's topics
	count Count  //exhaustruct:optional
}

// CounterEvents tells the pages and the other replicas of a counter about its changes.
type CounterEvents interface {
	bennu.Topic
	Changed(lv bennu.Ctx, count Count)
}

// CounterPeers lets a replica that starts a counter ask the other replicas for its count.
type CounterPeers interface {
	bennu.Topic
	Joined(lv bennu.Ctx)
}

// OnInit subscribes the counter to both topics and asks the other replicas for the count.
func (c *Counter) OnInit(lv bennu.Ctx) error {
	if err := (CounterEventsTopic{Name: c.id}).Subscribe(lv, c); err != nil {
		return err
	}
	if err := (CounterPeersTopic{Name: c.id}).Subscribe(lv, c); err != nil {
		return err
	}
	return CounterPeersTopic{Name: c.id}.Joined(lv)
}

// Get returns the count.
func (c *Counter) Get(bennu.Ctx) (Count, error) { return c.count, nil }

// Add changes the count by delta and returns it.
func (c *Counter) Add(lv bennu.Ctx, delta int) (Count, error) { return c.set(lv, c.count.N+delta) }

// Reset sets the count to zero and returns it.
func (c *Counter) Reset(lv bennu.Ctx) (Count, error) { return c.set(lv, 0) }

// Changed takes the count of another replica when it is newer.
func (c *Counter) Changed(_ bennu.Ctx, count Count) {
	if count.Version > c.count.Version {
		c.count = count
	}
}

// Joined announces the count for a replica that has just started this counter.
func (c *Counter) Joined(lv bennu.Ctx) {
	if c.count.Version == 0 {
		return
	}
	if err := (CounterEventsTopic{Name: c.id}).Changed(lv, c.count); err != nil {
		lv.Warn("announce failed", "counter", c.id, "error", err.Error())
	}
}

// set stores the count as a new version and announces it.
func (c *Counter) set(lv bennu.Ctx, n int) (Count, error) {
	c.count = Count{N: n, Version: c.count.Version + 1}
	return c.count, CounterEventsTopic{Name: c.id}.Changed(lv, c.count)
}
