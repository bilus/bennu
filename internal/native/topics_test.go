package native_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/native"
)

// listener is a subscriber that keeps the calls it takes; a full one takes none.
type listener struct {
	full  bool
	calls []string
}

func (l *listener) Deliver(m actorsys.Message) bool {
	if l.full {
		return false
	}
	l.calls = append(l.calls, fmt.Sprint(m.Name, m.Args))
	return true
}

// crowd is a subscriber whose type cannot be compared.
type crowd []string

func (crowd) Deliver(actorsys.Message) bool { return true }

var (
	added = actorsys.TopicAddress{Type: "shop.CartEvents", Name: "c1"}
	other = actorsys.TopicAddress{Type: "shop.CartEvents", Name: "c2"}
)

// subscribe subscribes each listener to the topic.
func subscribe(t *testing.T, s *native.ActorSystem, topic actorsys.TopicAddress, listeners ...*listener) {
	t.Helper()
	for _, l := range listeners {
		if err := s.Subscribe(topic, l); err != nil {
			t.Fatal(err)
		}
	}
}

func TestABroadcastReachesTheSubscribersOfItsTopicAndCountsThem(t *testing.T) {
	s := native.NewActorSystem()
	first, second, elsewhere := new(listener), new(listener), new(listener)
	subscribe(t, s, added, first, second)
	subscribe(t, s, other, elsewhere)
	reached, err := s.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}})
	if err != nil || reached != 2 {
		t.Fatalf("Broadcast = %d, %v; want 2", reached, err)
	}
	want := []string{"Added[5]"}
	if !slices.Equal(first.calls, want) || !slices.Equal(second.calls, want) || len(elsewhere.calls) != 0 {
		t.Fatalf("the listeners took %v, %v and %v; want %v twice and none", first.calls, second.calls, elsewhere.calls, want)
	}
}

func TestABroadcastWithoutSubscribersReachesNone(t *testing.T) {
	reached, err := native.NewActorSystem().Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}})
	if err != nil || reached != 0 {
		t.Fatalf("Broadcast = %d, %v; want 0", reached, err)
	}
}

func TestABroadcastLeavesASubscriberThatRefusesTheCallOutOfTheCount(t *testing.T) {
	s := native.NewActorSystem()
	open, full := new(listener), &listener{full: true, calls: nil}
	subscribe(t, s, added, open, full)
	reached, err := s.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}})
	if err != nil || reached != 1 {
		t.Fatalf("Broadcast = %d, %v; want 1", reached, err)
	}
}

func TestASecondSubscribeOfTheSamePairDeliversEachCallOnce(t *testing.T) {
	s := native.NewActorSystem()
	l := new(listener)
	subscribe(t, s, added, l, l)
	reached, err := s.Broadcast(added, actorsys.Message{Name: "Added", Args: []any{5}})
	if err != nil || reached != 1 || len(l.calls) != 1 {
		t.Fatalf("Broadcast = %d, %v with the calls %v; want one call", reached, err, l.calls)
	}
}

func TestUnsubscribeRemovesTheSubscriberFromEveryTopic(t *testing.T) {
	s := native.NewActorSystem()
	leaving, staying := new(listener), new(listener)
	subscribe(t, s, added, leaving, staying)
	subscribe(t, s, other, leaving)
	s.Unsubscribe(leaving)
	for topic, want := range map[actorsys.TopicAddress]int{added: 1, other: 0} {
		if reached, err := s.Broadcast(topic, actorsys.Message{Name: "Added", Args: []any{5}}); err != nil || reached != want {
			t.Fatalf("Broadcast to %v = %d, %v; want %d", topic, reached, err, want)
		}
	}
	if len(leaving.calls) != 0 || len(staying.calls) != 1 {
		t.Fatalf("the listeners took %v and %v; want none and one call", leaving.calls, staying.calls)
	}
}

func TestSubscribeRefusesWhatItCannotKeep(t *testing.T) {
	s := native.NewActorSystem()
	for name, c := range map[string]struct {
		topic actorsys.TopicAddress
		sub   actorsys.Subscriber
		want  string
	}{
		"no subscriber":    {added, nil, "native: subscribe: the subscriber is nil"},
		"not comparable":   {added, crowd{"a"}, "native: subscribe: a subscriber of type native_test.crowd cannot be compared"},
		"topic of no type": {actorsys.TopicAddress{Type: "", Name: "c1"}, new(listener), "native: subscribe: the topic has no type"},
	} {
		if err := s.Subscribe(c.topic, c.sub); err == nil || err.Error() != c.want {
			t.Errorf("%s: Subscribe = %v; want %s", name, err, c.want)
		}
		s.Unsubscribe(c.sub) // must not panic
	}
	if _, err := s.Broadcast(actorsys.TopicAddress{Type: "", Name: "c1"}, actorsys.Message{Name: "Added", Args: nil}); err == nil || err.Error() != "native: broadcast Added: the topic has no type" {
		t.Errorf("Broadcast = %v; want the error of a topic of no type", err)
	}
}
