package native_test

import (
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
