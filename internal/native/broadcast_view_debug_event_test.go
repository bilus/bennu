package native_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

// publishedBus records the topics of the published messages.
type publishedBus struct {
	bus.Bus

	topics []bus.TopicAddress //exhaustruct:optional
}

func (b *publishedBus) Publish(to bus.TopicAddress, _ bus.Message) error {
	b.topics = append(b.topics, to)
	return nil
}

// newPublishingSystem returns a system on the bus, and the PID of a view of that system.
func newPublishingSystem(t *testing.T, on bus.Bus, view actorsys.Process, opts ...native.Option) (*native.ActorSystem, actorsys.PID) {
	t.Helper()
	sys, err := native.NewActorSystemWith(on, bus.LocalRegistry(), opts...)
	if err != nil {
		t.Fatal(err)
	}
	return sys, sys.RegisterView(view)
}

func castOf(view actorsys.PID) actorsys.Message {
	return eventlog.NewViewDebugMessage(eventlog.CastEntry{
		Entry: eventlog.Entry{ID: bus.EventID{Process: view, Number: 1}, Start: time.Now(), Process: "/tasks", Name: "Added"},
		Args:  "secret",
	})
}

func TestActorSystem_BroadcastViewDebugEvent_staysOnNode(t *testing.T) {
	on := &publishedBus{Bus: bus.Local()}
	subscriber := new(listener)
	sys, pid := newPublishingSystem(t, on, subscriber)
	if err := sys.SubscribeLocalOnly(eventlog.NewViewDebugTopic(pid), pid); err != nil {
		t.Fatal(err)
	}
	for _, view := range []actorsys.PID{pid, {Node: "elsewhere", ID: 7}} {
		if err := sys.BroadcastViewDebugEvent(view, castOf(view)); err != nil {
			t.Fatal(err)
		}
	}
	if len(subscriber.calls) != 1 || !strings.HasPrefix(subscriber.calls[0], "OnCast[") {
		t.Errorf("the subscriber got %v; want one OnCast", subscriber.calls)
	}
	if len(on.topics) != 0 {
		t.Errorf("the bus got messages of the topics %v; want none", on.topics)
	}
}

func TestActorSystem_BroadcastViewDebugEvent_globalReachesBus(t *testing.T) {
	on := &publishedBus{Bus: bus.Local()}
	sys, pid := newPublishingSystem(t, on, new(listener), native.WithGlobalViewDebugEvents())
	remote := actorsys.PID{Node: "elsewhere", ID: 7}
	for _, view := range []actorsys.PID{pid, remote} {
		if err := sys.BroadcastViewDebugEvent(view, castOf(view)); err != nil {
			t.Fatal(err)
		}
	}
	want := []bus.TopicAddress{eventlog.NewViewDebugTopic(pid).Address(), eventlog.NewViewDebugTopic(remote).Address()}
	if !slices.Equal(on.topics, want) {
		t.Errorf("the bus got messages of the topics %v; want %v", on.topics, want)
	}
}
