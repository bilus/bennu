package main

import (
	"testing"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

// replica is one copy of the program with its context for calls.
type replica struct {
	*counters

	lv bennu.Ctx
}

// twoReplicas returns two copies of the program on one transport, as two processes on NATS have them.
func twoReplicas(t *testing.T) (a, b replica) {
	t.Helper()
	transport := test.NewTransport()
	start := func(on bus.Transport) replica {
		app, err := bennu.NewApp(bennu.WithBus(bus.Network(on)))
		if err != nil {
			t.Fatal(err)
		}
		return replica{counters: newCounters(app), lv: app.Ctx(t.Context())}
	}
	return start(transport), start(transport.Peer())
}

// started returns the replica's actor of the counter.
func (r replica) started(t *testing.T, id string) CounterRef {
	t.Helper()
	ref, err := r.counter(id)
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

// assertCount waits until the replica's actor of the counter holds the count n.
func (r replica) assertCount(t *testing.T, id string, n int) {
	t.Helper()
	ref := r.started(t, id)
	var got Count
	test.AssertEventually(t, func() bool {
		var err error
		got, err = ref.Get(r.lv)
		return err == nil && got.N == n
	}, "the count %d; the replica holds %+v", n, &got)
}

func TestCounter_Add_reachesOtherReplica(t *testing.T) {
	a, b := twoReplicas(t)
	b.started(t, "c1")
	b.started(t, "c2")
	for range 2 {
		if _, err := a.started(t, "c1").Add(a.lv, 1); err != nil {
			t.Fatal(err)
		}
	}
	b.assertCount(t, "c1", 2)
	if _, err := b.started(t, "c1").Reset(b.lv); err != nil {
		t.Fatal(err)
	}
	a.assertCount(t, "c1", 0)
	b.assertCount(t, "c2", 0)
}

func TestCounter_Init_takesCountOfOtherReplica(t *testing.T) {
	a, b := twoReplicas(t)
	if _, err := a.started(t, "c1").Add(a.lv, 5); err != nil {
		t.Fatal(err)
	}
	// NOTE: The replica b starts its actor after the change, so it learns the count by asking.
	b.assertCount(t, "c1", 5)
}
