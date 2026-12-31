package bennu_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bilus/bennu"
	testactor "github.com/bilus/bennu/internal/test/actor"
	"github.com/bilus/bennu/livegen"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

func TestWithBus_broadcastReachesActorOfAnotherApp(t *testing.T) {
	transport := test.NewTransport()
	here := newApp(t, bennu.WithBus(bus.Network(transport)))
	there := newApp(t, bennu.WithBus(bus.Network(transport.Peer())))
	heard := make(chan int, 1)
	if _, err := bennu.Spawn(there.Ctx(t.Context()), func() (*testactor.Listener, error) {
		return testactor.NewListener("t1", heard), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := (testactor.TallyEventsTopic{Name: "t1"}).Added(here.Ctx(t.Context()), 5); err != nil {
		t.Fatal(err)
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

// twoApps returns two apps on one transport, as two processes of an application are.
func twoApps(t *testing.T) (here, there bennu.App) {
	t.Helper()
	transport := test.NewTransport()
	return newApp(t, bennu.WithBus(bus.Network(transport))), newApp(t, bennu.WithBus(bus.Network(transport.Peer())))
}

// tallyIn starts a tally in the app and returns its Ref.
func tallyIn(t *testing.T, app bennu.App) testactor.TallyRef {
	t.Helper()
	ref, err := bennu.Spawn(app.Ctx(t.Context()), func() (*testactor.Tally, error) { return testactor.NewTally("t1", nil), nil })
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

func TestWithBus_callReachesActorOfAnotherApp(t *testing.T) {
	here, there := twoApps(t)
	lv, far := here.Ctx(t.Context()), tallyIn(t, there)
	if total, err := far.Add(lv, 2); total != 2 || err != nil {
		t.Fatalf("Add = %d, %v; want 2", total, err)
	}
	if err := far.Reset(lv); err != nil {
		t.Fatalf("Reset = %v", err)
	}
	if total, err := far.Add(lv, 3); total != 3 || err != nil {
		t.Fatalf("Add after Reset = %d, %v; want 3", total, err)
	}
	absent := testactor.TallyRef{PID: bennu.PID{Node: far.PID.Node, ID: far.PID.ID + 1000}, Name: ""}
	if _, err := absent.Add(lv, 1); !errors.Is(err, bennu.ErrNoProcess) {
		t.Fatalf("Add on a PID without a process = %v; want ErrNoProcess", err)
	}
}

func TestWithBus_callReachesViewOfAnotherApp(t *testing.T) {
	transport := test.NewTransport()
	here := newApp(t, bennu.WithBus(bus.Network(transport)))
	_, conn, page := openDesk(t, bennu.WithBus(bus.Network(transport.Peer())))
	desk := livegen.NewActorAddress[deskPage](page, "")
	lv := here.Ctx(t.Context())
	if before, err := livegen.Call[string](lv, desk, "Rename", "new"); before != "old" || err != nil {
		t.Fatalf("Rename = %q, %v; want the label before, old", before, err)
	}
	if _, update, err := conn.ReadMessage(); err != nil || !strings.Contains(string(update), "label new") {
		t.Fatalf("the view's update, read with %v, lacks the new label:\n%s", err, update)
	}
	kept, err := livegen.Call[string](lv, desk, "Rename", "")
	if kept != "new" || err == nil || !strings.HasSuffix(err.Error(), errNoLabel.Error()) {
		t.Fatalf("Rename without a label = %q, %v; want the kept label new beside the text of the handler's error", kept, err)
	}
	if _, err := livegen.Call[string](lv, desk, "Vanish"); !errors.Is(err, bennu.ErrBadCall) {
		t.Fatalf("a call of a method that the view lacks = %v; want ErrBadCall", err)
	}
}

func TestWithBus_pidFromTopicMessageIsCallable(t *testing.T) {
	here, there := twoApps(t)
	type addition struct {
		total int
		err   error
	}
	added := make(chan addition, 1)
	if _, err := bennu.Spawn(there.Ctx(t.Context()), func() (*testactor.Clerk, error) {
		return testactor.NewClerk("d1", func(total int, err error) { added <- addition{total, err} }), nil
	}); err != nil {
		t.Fatal(err)
	}
	lv, near := here.Ctx(t.Context()), tallyIn(t, here)
	if err := (testactor.TallyOpeningsTopic{Name: "d1"}).Opened(lv, near.PID); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-added:
		if got.total != 1 || got.err != nil {
			t.Fatalf("the clerk of the other app added %d, %v; want 1", got.total, got.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the clerk of the other app called nothing")
	}
	if total, err := near.Total(lv); total != 1 || err != nil {
		t.Fatalf("Total = %d, %v; want the clerk's addition", total, err)
	}
}

func TestWithBus_callTimeoutForDeadNode(t *testing.T) {
	here, _ := twoApps(t)
	lv := here.Ctx(t.Context()).WithActorCallTimeout(20 * time.Millisecond)
	gone := testactor.TallyRef{PID: bennu.PID{Node: "gone", ID: 1}, Name: ""}
	if _, err := gone.Add(lv, 1); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Add on a node that left = %v; want the deadline's error", err)
	}
}

// badDeafTransport refuses every subscription.
type badDeafTransport struct{}

var errDeaf = errors.New("the transport takes no subscription")

func (badDeafTransport) Publish(string, []byte) error { return nil }

func (badDeafTransport) Subscribe(string, func([]byte)) (func(), error) { return nil, errDeaf }

func TestNewApp_errorOfBusThatRefusesToServe(t *testing.T) {
	if _, err := bennu.NewApp(bennu.WithBus(bus.Network(badDeafTransport{}))); !errors.Is(err, errDeaf) {
		t.Fatalf("NewApp = %v; want the error of the transport", err)
	}
}
