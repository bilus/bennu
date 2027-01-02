package native_test

import (
	"errors"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

// countingBus counts the topic messages and the topic subscriptions that it gets.
type countingBus struct {
	bus.Bus

	published, subscribed, unsubscribed atomic.Int32
}

func (b *countingBus) Publish(bus.TopicAddress, bus.Message) error {
	b.published.Add(1)
	return nil
}

func (b *countingBus) Subscribe(bus.Topic, func(bus.Message)) (func(), error) {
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

func TestActorSystem_BroadcastLocalOnly_reachesSubscribersOfThisNode(t *testing.T) {
	sys, counting := newCountingSystem(t)
	sub := &listener{full: false, calls: nil}
	view := sys.Register(sub)
	if err := sys.SubscribeLocalOnly(bus.NewTopic(scores, nil), view); err != nil {
		t.Fatal(err)
	}
	added := actorsys.Message{Name: "Added", Args: []any{5}}
	if err := sys.BroadcastLocalOnly(scores, added); err != nil {
		t.Fatal(err)
	}
	sys.Unregister(view)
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
	firstPID, secondPID := sys.Register(first), sys.Register(second)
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
	if err := sys.SubscribeLocalOnly(topic, sys.Register(new(listener))); err != nil {
		t.Fatal(err)
	}
	if err := sys.Subscribe(topic, sys.Register(new(listener))); err != nil {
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
	view := sys.Register(sub)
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
