package bennu_test

import (
	"testing"
	"time"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/actortest"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

func TestWithBus_broadcastReachesActorOfAnotherApp(t *testing.T) {
	transport := test.NewTransport()
	here := bennu.NewApp(bennu.WithBus(bus.Network(transport)))
	there := bennu.NewApp(bennu.WithBus(bus.Network(transport.Peer())))
	heard := make(chan int, 1)
	if _, err := bennu.Spawn(there.Ctx(t.Context()), func() (*actortest.Listener, error) {
		return actortest.NewListener("t1", heard), nil
	}); err != nil {
		t.Fatal(err)
	}
	reached, err := (actortest.TallyEventsTopic{Name: "t1"}).Added(here.Ctx(t.Context()), 5)
	if err != nil || reached != 0 {
		t.Fatalf("Added = %d, %v; want 0, since this app has no subscriber", reached, err)
	}
	select {
	case total := <-heard:
		if total != 5 {
			t.Fatalf("the listener of the other app heard %d; want 5", total)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the listener of the other app heard nothing")
	}
}
