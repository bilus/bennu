package main

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/bilus/bennu"
	bennunats "github.com/bilus/bennu-nats"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

// freeAddress returns a loopback address that no program listens at.
func freeAddress(b *testing.B) string {
	b.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.Fatal(err)
	}
	defer l.Close() //nolint:errcheck // the listener only reserved the port
	return l.Addr().String()
}

// natsReplica returns a copy of the program with its own NATS server in the cluster "bench".
func natsReplica(b *testing.B, listen string, peers ...string) replica {
	b.Helper()
	transport, err := bennunats.Serve(bennunats.Cluster{Name: "bench", Listen: listen, Peers: peers})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(transport.Close)
	app, err := bennu.NewApp(bennu.WithBus(bus.Network(transport)))
	if err != nil {
		b.Fatal(err)
	}
	return replica{counters: newCounters(app), lv: app.Ctx(b.Context())}
}

// farCounter returns a caller and the Ref of a counter that runs in another replica, once a call reaches it.
// NOTE: The servers join in the background, so the first calls may reach nobody.
func farCounter(b *testing.B) (replica, CounterRef) {
	b.Helper()
	first := freeAddress(b)
	owner, caller := natsReplica(b, first), natsReplica(b, freeAddress(b), first)
	far := owner.started(b, "c1")
	test.AssertEventually(b, func() bool {
		ctx, cancel := context.WithTimeout(b.Context(), 100*time.Millisecond)
		defer cancel()
		_, err := far.Get(caller.lv.WithContext(ctx))
		return err == nil
	}, "a call from one replica to the other")
	return caller, far
}

func BenchmarkCounterRef_Get_overNATS(b *testing.B) {
	caller, far := farCounter(b)
	for b.Loop() {
		if _, err := far.Get(caller.lv); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCounterRef_Get_overNATSFromManyCallers(b *testing.B) {
	caller, far := farCounter(b)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := far.Get(caller.lv); err != nil {
				b.Error(err)
				return
			}
		}
	})
}
