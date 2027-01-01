package native_test

import (
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

// countingBus counts the topic messages and the topic subscriptions that it gets.
type countingBus struct {
	bus.Bus

	published, subscribed atomic.Int32
}

func (b *countingBus) Publish(bus.TopicAddress, bus.Message) error {
	b.published.Add(1)
	return nil
}

func (b *countingBus) Subscribe(bus.Topic, func(bus.Message)) (func(), error) {
	b.subscribed.Add(1)
	return func() {}, nil
}

func newCountingSystem(t *testing.T) (*native.ActorSystem, *countingBus) {
	t.Helper()
	counting := new(countingBus)
	counting.Bus = bus.Local()
	sys, err := native.NewActorSystemWith(counting, bus.LocalRegistry())
	if err != nil {
		t.Fatal(err)
	}
	return sys, counting
}

// staysLocal fails the test if the bus got a topic message or a topic subscription.
func (b *countingBus) staysLocal(t *testing.T) {
	t.Helper()
	if published, subscribed := b.published.Load(), b.subscribed.Load(); published != 0 || subscribed != 0 {
		t.Fatalf("the bus got %d messages and %d subscriptions; want none", published, subscribed)
	}
}

func TestConn_Spawn_crashReportStaysOnNode(t *testing.T) {
	sys, counting := newCountingSystem(t)
	c := native.NewConn(sys, keepReply)
	defer c.Close()
	collect(c)
	monitor := new(page)
	monitor.infos = make(chan actorsys.Message, 1)
	crashing := new(page)
	crashing.panics = true
	c.Spawn(interpreter.New(monitor), joinOf("m", "1", "1", joinOfView("m")))
	c.Spawn(interpreter.New(crashing), joinOf("t", "2", "2", joinOfView("t")), "m")
	select {
	case m := <-monitor.infos:
		if crashReport(m) == nil {
			t.Fatalf("the monitor got %+v; want the crash report", m)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the monitor got no crash report")
	}
	counting.staysLocal(t)
}

func TestActorSystem_BroadcastLocalOnly_reachesSubscribersOfThisNode(t *testing.T) {
	sys, counting := newCountingSystem(t)
	sub := &listener{full: false, calls: nil}
	view := sys.RegisterView(sub)
	if err := sys.SubscribeLocalOnly(bus.NewTopic(scores, nil), view); err != nil {
		t.Fatal(err)
	}
	added := actorsys.Message{Name: "Added", Args: []any{5}}
	if err := sys.BroadcastLocalOnly(scores, added); err != nil {
		t.Fatal(err)
	}
	sys.UnregisterView(view)
	if err := sys.BroadcastLocalOnly(scores, added); err != nil {
		t.Fatal(err)
	}
	if got := sub.calls; !reflect.DeepEqual(got, []string{"Added[5]"}) {
		t.Fatalf("the subscriber got %+v; want one message before its end", got)
	}
	counting.staysLocal(t)
}

func TestActorSystem_Subscribe_reachesBusAfterSubscribeLocalOnly(t *testing.T) {
	sys, counting := newCountingSystem(t)
	topic := bus.NewTopic(scores, nil)
	if err := sys.SubscribeLocalOnly(topic, sys.RegisterView(new(listener))); err != nil {
		t.Fatal(err)
	}
	if err := sys.Subscribe(topic, sys.RegisterView(new(listener))); err != nil {
		t.Fatal(err)
	}
	if got := counting.subscribed.Load(); got != 1 {
		t.Fatalf("the bus got %d subscriptions; want 1", got)
	}
}
