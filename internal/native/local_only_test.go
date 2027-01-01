package native_test

import (
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

// countingBus counts the topic messages and the topic subscriptions that it gets.
type countingBus struct {
	bus.Bus

	published, subscribed, unsubscribed atomic.Int32
	refuses                             bool // makes Subscribe fail
}

func (b *countingBus) Publish(bus.TopicAddress, bus.Message) error {
	b.published.Add(1)
	return nil
}

func (b *countingBus) Subscribe(bus.Topic, func(bus.Message)) (func(), error) {
	if b.refuses {
		return nil, errors.New("no connection")
	}
	b.subscribed.Add(1)
	return func() { b.unsubscribed.Add(1) }, nil
}

func newCountingSystem(t *testing.T, opts ...native.Option) (*native.ActorSystem, *countingBus) {
	t.Helper()
	counting := new(countingBus)
	counting.Bus = bus.Local()
	sys, err := native.NewActorSystemWith(counting, bus.LocalRegistry(), opts...)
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
	checkSubscriberGetsCrash(t, sys)
	counting.staysLocal(t)
}

// channelListener sends its messages to a channel.
type channelListener struct {
	listener

	messages chan actorsys.Message
}

func (l *channelListener) Deliver(m actorsys.Message) bool {
	l.messages <- m
	return true
}

func TestConn_Spawn_globalCrashReportReachesOtherNode(t *testing.T) {
	transport := test.NewTransport()
	here, err := native.NewActorSystemWith(bus.Network(transport), bus.LocalRegistry(), native.WithGlobalViewDebugEvents())
	if err != nil {
		t.Fatal(err)
	}
	there := systemOn(t, bus.Network(transport.Peer()))
	remote := new(channelListener)
	remote.messages = make(chan actorsys.Message, 1)
	crashing := here.RegisterView(new(listener))
	crashing.ID++ // the next view of the node
	if err := there.Subscribe(eventlog.NewViewDebugTopic(crashing), there.RegisterView(remote)); err != nil {
		t.Fatal(err)
	}
	c := native.NewConn(here, keepReply)
	defer c.Close()
	collect(c)
	view := new(page)
	view.panics = true
	c.Spawn(interpreter.New(view), joinOf("t", "1", "1", joinOfView("t")))
	select {
	case m := <-remote.messages:
		if crash := crashReport(m); crash == nil || !strings.Contains(crash.Message, "scripted page panic") {
			t.Fatalf("the other node got %+v; want the crash report", m)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the other node got no crash report")
	}
}

func TestConn_Spawn_debugSubscriberGetsCrashReportWithoutBus(t *testing.T) {
	sys, counting := newCountingSystem(t, native.WithGlobalViewDebugEvents())
	counting.refuses = true
	checkSubscriberGetsCrash(t, sys)
}

// checkSubscriberGetsCrash fails the test unless the subscriber of a crashing page gets its report.
func checkSubscriberGetsCrash(t *testing.T, sys *native.ActorSystem) {
	t.Helper()
	c := native.NewConn(sys, keepReply)
	defer c.Close()
	collect(c)
	subscriber := new(page)
	subscriber.infos = make(chan actorsys.Message, 1)
	crashing := new(page)
	crashing.panics = true
	c.Spawn(interpreter.New(subscriber), joinOf("m", "1", "1", joinOfView("m")))
	c.Spawn(interpreter.New(crashing), joinOf("t", "2", "2", joinOfView("t")), "m")
	select {
	case m := <-subscriber.infos:
		if crashReport(m) == nil {
			t.Fatalf("the subscriber got %+v; want the crash report", m)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the subscriber got no crash report")
	}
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

func TestActorSystem_Unsubscribe_keepsOtherSubscriber(t *testing.T) {
	sys, counting := newCountingSystem(t)
	topic := bus.NewTopic(scores, nil)
	first, second := new(listener), new(listener)
	firstPID, secondPID := sys.RegisterView(first), sys.RegisterView(second)
	if err := errors.Join(sys.Subscribe(topic, firstPID), sys.Subscribe(topic, secondPID)); err != nil {
		t.Fatal(err)
	}
	sys.Unsubscribe(scores, firstPID)
	if err := sys.BroadcastLocalOnly(scores, actorsys.Message{Name: "Added", Args: []any{5}}); err != nil {
		t.Fatal(err)
	}
	if len(first.calls) != 0 || len(second.calls) != 1 || counting.unsubscribed.Load() != 0 {
		t.Fatalf("the subscribers got %v and %v; want one message for the second", first.calls, second.calls)
	}
	sys.Unsubscribe(scores, secondPID)
	if got := counting.unsubscribed.Load(); got != 1 {
		t.Fatalf("the last Unsubscribe ended %d subscriptions of the bus; want 1", got)
	}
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

func TestActorSystem_Subscribe_deliversOnceAfterSubscribeLocalOnly(t *testing.T) {
	sys, _ := newCountingSystem(t)
	topic := bus.NewTopic(scores, nil)
	sub := new(listener)
	view := sys.RegisterView(sub)
	if err := errors.Join(sys.SubscribeLocalOnly(topic, view), sys.Subscribe(topic, view)); err != nil {
		t.Fatal(err)
	}
	if err := sys.Broadcast(scores, actorsys.Message{Name: "Added", Args: []any{5}}); err != nil {
		t.Fatal(err)
	}
	if got := sub.calls; !reflect.DeepEqual(got, []string{"Added[5]"}) {
		t.Fatalf("the subscriber got %+v; want one message", got)
	}
}
