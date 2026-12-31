package native_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

// systemOn returns an actor system on the bus and fails the test on an error.
func systemOn(t testing.TB, on bus.Bus) *native.ActorSystem {
	t.Helper()
	s, err := native.NewActorSystemWith(on, bus.LocalRegistry())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// twoSystems returns two actor systems on one transport, as two processes of an application have them.
func twoSystems(t testing.TB) (here, there *native.ActorSystem) {
	t.Helper()
	transport := test.NewTransport()
	return systemOn(t, bus.Network(transport)), systemOn(t, bus.Network(transport.Peer()))
}

func TestActorSystem_Broadcast_reachesSubscribersOfOtherProcessOnce(t *testing.T) {
	here, there := twoSystems(t)
	local, remote, second, elsewhere := new(listener), new(listener), new(listener), new(listener)
	subscribe(t, here, added, local)
	subscribe(t, there, added, remote, second)
	subscribe(t, there, other, elsewhere)
	if err := here.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}}); err != nil {
		t.Fatal(err)
	}
	arrived := []string{"Added[5]"}
	if !slices.Equal(local.calls, arrived) || !slices.Equal(remote.calls, arrived) || !slices.Equal(second.calls, arrived) {
		t.Fatalf("the listeners took %v here, %v and %v there; want the message once each", local.calls, remote.calls, second.calls)
	}
	if len(elsewhere.calls) != 0 {
		t.Fatalf("the subscriber of another topic took %v", elsewhere.calls)
	}
}

func TestActorSystem_Broadcast_reachesLaterSubscriberOfEmptiedTopicOnce(t *testing.T) {
	here, there := twoSystems(t)
	first, later := new(listener), new(listener)
	there.UnregisterView(subscribe(t, there, added, first)[0])
	subscribe(t, there, added, later)
	if err := here.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}}); err != nil {
		t.Fatal(err)
	}
	if len(first.calls) != 0 || len(later.calls) != 1 {
		t.Fatalf("the ended view took %v and the later one %v; want none and one message", first.calls, later.calls)
	}
}

func TestActorSystem_Broadcast_sendsPIDToOtherProcess(t *testing.T) {
	here, there := twoSystems(t)
	local, remote := new(listener), new(listener)
	started := subscribe(t, here, added, local)[0]
	subscribe(t, there, added, remote)
	if err := here.Broadcast(added, actorsys.Message{Name: "Started", Args: []any{started}}); err != nil {
		t.Fatal(err)
	}
	arrived := []string{"Started[" + started.String() + "]"}
	if !slices.Equal(local.calls, arrived) || !slices.Equal(remote.calls, arrived) {
		t.Fatalf("the listeners took %v here and %v in the other process; want %v each", local.calls, remote.calls, arrived)
	}
}

// meteredBus is a bus that counts its open subscriptions and fails on request.
type meteredBus struct {
	bus.Bus

	open int
	err  error //exhaustruct:optional when set, the error of Publish and Subscribe
}

func (b *meteredBus) Publish(to bus.TopicAddress, m bus.Message) error {
	if b.err != nil {
		return b.err
	}
	return b.Bus.Publish(to, m) //nolint:wrapcheck // the test reads the error as it is
}

func (b *meteredBus) Subscribe(topic bus.Topic, deliver func(bus.Message)) (func(), error) {
	if b.err != nil {
		return nil, b.err
	}
	unsubscribe, err := b.Bus.Subscribe(topic, deliver)
	b.open++
	return func() { b.open--; unsubscribe() }, err //nolint:wrapcheck // the test reads the error as it is
}

func TestActorSystem_UnregisterView_endsBusSubscriptionWithLastSubscriber(t *testing.T) {
	metered := &meteredBus{Bus: bus.Network(test.NewTransport()), open: 0}
	s := systemOn(t, metered)
	views := subscribe(t, s, added, new(listener), new(listener))
	subscribe(t, s, other, new(listener))
	if metered.open != 2 {
		t.Fatalf("the system holds %d subscriptions at the bus; want 2, one per topic", metered.open)
	}
	s.UnregisterView(views[0])
	if metered.open != 2 {
		t.Fatalf("after one of two subscribers ended the system holds %d subscriptions; want 2", metered.open)
	}
	s.UnregisterView(views[1])
	if metered.open != 1 {
		t.Fatalf("after the topic's last subscriber ended the system holds %d subscriptions; want 1", metered.open)
	}
}

func TestActorSystem_Subscribe_errorOfBusLeavesNoSubscriber(t *testing.T) {
	metered := &meteredBus{Bus: bus.Local(), open: 0, err: errors.New("the bus is closed")}
	s := systemOn(t, metered)
	l := new(listener)
	if err := s.Subscribe(bus.NewTopic(added, cartEvents), s.RegisterView(l)); !errors.Is(err, metered.err) {
		t.Fatalf("Subscribe = %v; want the error of the bus", err)
	}
	metered.err = nil
	if err := s.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}}); err != nil || len(l.calls) != 0 {
		t.Fatalf("Broadcast = %v with the calls %v; want no call, since the subscription failed", err, l.calls)
	}
}

func TestActorSystem_Broadcast_errorOfBusAfterLocalDelivery(t *testing.T) {
	metered := &meteredBus{Bus: bus.Local(), open: 0}
	s := systemOn(t, metered)
	l := new(listener)
	subscribe(t, s, added, l)
	metered.err = errors.New("the bus is closed")
	err := s.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}})
	if !errors.Is(err, metered.err) || len(l.calls) != 1 {
		t.Fatalf("Broadcast = %v with %v delivered; want the error of the bus and one message", err, l.calls)
	}
}
