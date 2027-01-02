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
	"github.com/gorilla/websocket"
)

// hireTally starts a tally under the name in the app, unless one holds it.
func hireTally(t *testing.T, app bennu.App, name string) (ref testactor.TallyRef, started bool, err error) {
	t.Helper()
	return bennu.SpawnNamed(app.Ctx(t.Context()), func() (*testactor.Tally, error) { return testactor.NewTally(name, nil), nil }, name) //nolint:wrapcheck // the test reads the error as it is
}

func TestApp_Stop_freesNames(t *testing.T) {
	here, there := twoReplicas(t)
	first, _, err := hireTally(t, there, "a")
	if err != nil {
		t.Fatal(err)
	}
	if held, started, err := hireTally(t, here, "a"); held != first || started || err != nil {
		t.Fatalf("SpawnNamed beside the other replica's tally = %v, %v, %v; want %v", held, started, err, first)
	}
	if err := there.Stop(); err != nil {
		t.Fatal(err)
	}
	next, started, err := hireTally(t, here, "a")
	if err != nil || !started || next.PID.Node == first.PID.Node {
		t.Fatalf("SpawnNamed after the other replica's Stop = %v, %v, %v; want a tally of this replica", next, started, err)
	}
	if _, err := first.Add(here.Ctx(t.Context()), 1); err != nil {
		t.Fatalf("Add through the Ref of the ended tally = %v; want the next tally of the name", err)
	}
}

func TestApp_Stop_refusesLaterSpawn(t *testing.T) {
	app := newApp(t)
	tally := tallyIn(t, app)
	if err := app.Stop(); err != nil {
		t.Fatal(err)
	}
	lv := app.Ctx(t.Context())
	if _, err := tally.Total(lv); !errors.Is(err, bennu.ErrNoProcess) {
		t.Fatalf("Total of a tally of the stopped app = %v; want ErrNoProcess", err)
	}
	if _, _, err := hireTally(t, app, "a"); err == nil || !strings.HasSuffix(err.Error(), "the actor system is stopped") {
		t.Fatalf("SpawnNamed in the stopped app = %v; want the error of a stopped system", err)
	}
	if _, err := bennu.Spawn(lv, func() (*testactor.Tally, error) { return testactor.NewTally("b", nil), nil }); err == nil {
		t.Fatal("Spawn in the stopped app started a tally")
	}
}

func TestApp_Stop_takesNoCallOfOtherApp(t *testing.T) {
	here, there := twoApps(t)
	far := tallyIn(t, there)
	if err := there.Stop(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := far.Total(here.Ctx(ctx)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a call to the stopped app = %v; want the deadline, since nothing answers", err)
	}
}

func TestApp_Stop_endsPageConnection(t *testing.T) {
	app := newApp(t)
	conn, _ := serveDesk(t, app)
	if err := app.Stop(); err != nil {
		t.Fatal(err)
	}
	checkAbnormalClosure(t, conn)
}

func TestApp_Stop_endsConnectionOfHangingPage(t *testing.T) {
	app := newApp(t)
	conn, page := serveDesk(t, app)
	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	if err := livegen.Cast(app.Ctx(t.Context()), livegen.NewActorAddress[deskPage](page, ""), "Hang", started, release); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := app.Stop(); err == nil || !strings.Contains(err.Error(), `view "/desk"`) || !strings.HasSuffix(err.Error(), "still runs") {
		t.Fatalf("Stop beside a hanging view = %v; want an error that names /desk", err)
	}
	checkAbnormalClosure(t, conn)
}

// checkAbnormalClosure fails the test unless the page's socket closes within 5 seconds, without a frame before.
// The client of a page connects again after an abnormal closure, not after a normal one.
func checkAbnormalClosure(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, update, err := conn.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseAbnormalClosure) {
		t.Fatalf("the page's socket gave %q, %v; want an abnormal closure", update, err)
	}
}

func TestWithBus_localRegistriesKeepOwnNames(t *testing.T) {
	here, there := twoApps(t)
	mine, started, err := hireTally(t, here, "a")
	if err != nil || !started {
		t.Fatalf("SpawnNamed here = %v, %v, %v; want a started tally", mine, started, err)
	}
	theirs, started, err := hireTally(t, there, "a")
	if err != nil || !started || theirs.PID == mine.PID {
		t.Fatalf("SpawnNamed there = %v, %v, %v; want that replica's own tally", theirs, started, err)
	}
	if _, err := mine.Add(here.Ctx(t.Context()), 2); err != nil {
		t.Fatal(err)
	}
	if total, err := theirs.Total(there.Ctx(t.Context())); total != 0 || err != nil {
		t.Fatalf("Total there = %d, %v; want 0, since the name means each replica's own tally", total, err)
	}
	if total, err := (testactor.TallyRef{PID: mine.PID, Name: ""}).Total(there.Ctx(t.Context())); total != 2 || err != nil {
		t.Fatalf("Total by PID from the other replica = %d, %v; want 2", total, err)
	}
}
