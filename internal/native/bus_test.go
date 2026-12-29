package native_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

// twoSystems returns two actor systems on one transport, as two processes of an application have them.
func twoSystems() (here, there *native.ActorSystem) {
	transport := test.NewTransport()
	return native.NewActorSystemWith(bus.Network(transport)), native.NewActorSystemWith(bus.Network(transport.Peer()))
}

func TestActorSystem_Broadcast_reachesSubscribersOfOtherProcessOnce(t *testing.T) {
	here, there := twoSystems()
	local, remote, second, elsewhere := new(listener), new(listener), new(listener), new(listener)
	subscribe(t, here, added, local)
	subscribe(t, there, added, remote, second)
	subscribe(t, there, other, elsewhere)
	reached, err := here.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}})
	if err != nil || reached != 1 {
		t.Fatalf("Broadcast = %d, %v; want 1, the subscriber of this process", reached, err)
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
	here, there := twoSystems()
	first, later := new(listener), new(listener)
	there.UnregisterView(subscribe(t, there, added, first)[0])
	subscribe(t, there, added, later)
	if _, err := here.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}}); err != nil {
		t.Fatal(err)
	}
	if len(first.calls) != 0 || len(later.calls) != 1 {
		t.Fatalf("the ended view took %v and the later one %v; want none and one message", first.calls, later.calls)
	}
}

func TestActorSystem_Broadcast_errorOnPIDForOtherProcesses(t *testing.T) {
	here, there := twoSystems()
	alone := native.NewActorSystem()
	local, remote, single := new(listener), new(listener), new(listener)
	subscribe(t, here, added, local)
	subscribe(t, there, added, remote)
	subscribe(t, alone, added, single)
	m := actorsys.Message{Name: "Started", Args: []any{actorsys.PID(7)}}
	reached, err := here.Broadcast(added, m)
	const want = "the PID <7> names no process outside its own program"
	if reached != 1 || err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Broadcast on a network bus = %d, %v; want 1 and an error with %q", reached, err, want)
	}
	if len(local.calls) != 1 || len(remote.calls) != 0 {
		t.Fatalf("the listeners took %v here and %v in the other process; want one message and none", local.calls, remote.calls)
	}
	if reached, err := alone.Broadcast(added, m); err != nil || reached != 1 {
		t.Fatalf("Broadcast on a local bus = %d, %v; want 1", reached, err)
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

func TestActorSystem_UnregisterView_endsFeedOfTopicWithLastSubscriber(t *testing.T) {
	metered := &meteredBus{Bus: bus.Network(test.NewTransport()), open: 0}
	s := native.NewActorSystemWith(metered)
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
	s := native.NewActorSystemWith(metered)
	if err := s.Subscribe(bus.NewTopic(added, cartEvents), s.RegisterView(new(listener))); !errors.Is(err, metered.err) {
		t.Fatalf("Subscribe = %v; want the error of the bus", err)
	}
	metered.err = nil
	if reached, err := s.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}}); reached != 0 || err != nil {
		t.Fatalf("Broadcast = %d, %v; want 0, since the subscription failed", reached, err)
	}
}

func TestActorSystem_Broadcast_errorOfBusAfterLocalDelivery(t *testing.T) {
	metered := &meteredBus{Bus: bus.Local(), open: 0}
	s := native.NewActorSystemWith(metered)
	l := new(listener)
	subscribe(t, s, added, l)
	metered.err = errors.New("the bus is closed")
	reached, err := s.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}})
	if reached != 1 || !errors.Is(err, metered.err) || len(l.calls) != 1 {
		t.Fatalf("Broadcast = %d, %v with %v delivered; want 1, the error of the bus and one message", reached, err, l.calls)
	}
}
