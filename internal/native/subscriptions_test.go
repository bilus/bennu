package native_test

import (
	"bytes"
	"errors"
	"log"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/message"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

// scores is the topic of these tests.
var scores = actorsys.TopicAddress{Type: "native_test.Scores", Name: "final"}

var errBoardBroke = errors.New("the board broke")

// board is a view that subscribes to scores in its Init.
type board struct {
	actor.Actor //exhaustruct:optional

	calls   chan actorsys.Message // the calls that the view applied
	breaks  bool                  // a client event fails
	entered chan struct{}         // a client event sends here when it starts
	hold    chan struct{}         // non-nil: a client event waits for its close
	lv      livectx.Ctx           //exhaustruct:optional // the context of Init
}

func newBoard() *board {
	return &board{calls: make(chan actorsys.Message, 100), breaks: false, entered: make(chan struct{}, 1), hold: nil}
}

func (b *board) Mount(livectx.Ctx) (any, error) { return b, nil }

func (b *board) Init(lv livectx.Ctx) error {
	b.lv = lv
	return livectx.Subscribe(lv, bus.NewTopic(scores, nil), b.PID()) //nolint:wrapcheck // the test reads no error of Init
}

func (*board) Render(livectx.Ctx, any) (*tree.Tree, error) {
	return tree.New([]string{"<p>board</p>"}), nil
}

func (b *board) HandleClientEvent(_ livectx.Ctx, state any, _ event.ClientEvent) (any, error) {
	if b.breaks {
		return state, errBoardBroke
	}
	b.entered <- struct{}{}
	if b.hold != nil {
		<-b.hold
	}
	return state, nil
}

func (b *board) HandleServerEvent(_ livectx.Ctx, state any, e event.ServerEvent) (any, error) {
	if call, ok := e.Payload.(actorsys.Message); ok {
		if call.Name == "Crash" {
			return state, errBoardBroke
		}
		b.calls <- call
	}
	return state, nil
}

// applied returns the next call that the board applied.
func (b *board) applied(t *testing.T) actorsys.Message {
	t.Helper()
	select {
	case call := <-b.calls:
		return call
	case <-time.After(2 * time.Second):
		t.Fatal("the board applied no call")
		return actorsys.Message{Name: "", Args: nil}
	}
}

// arena is one connection with the actor system of its views.
type arena struct {
	sys  *native.ActorSystem
	conn *native.Conn[message.Reply]
	in   *inbox
}

func newArena(t *testing.T) arena {
	t.Helper()
	sys := native.NewActorSystem()
	conn := native.NewConn(sys, keepReply)
	t.Cleanup(conn.Close)
	return arena{sys: sys, conn: conn, in: collect(conn)}
}

// open joins the board on the topic and waits for the reply of its mount.
func (a arena) open(t *testing.T, topic string, b *board) {
	t.Helper()
	before := len(a.in.got())
	withActors := interpreter.WithCtxHook(func(lv livectx.Ctx) livectx.Ctx { return livectx.WithActors(lv, a.sys) })
	a.conn.Spawn(interpreter.New(b, withActors), joinOf(topic, "", "", event.Join{View: "p", URL: "", ClientURL: "", Session: nil}))
	test.AssertEventually(t, func() bool { return len(a.in.got()) > before }, "the join's reply")
}

// score broadcasts one Added call.
func (a arena) score(t *testing.T, points int) {
	t.Helper()
	if err := a.sys.Broadcast(scores, actorsys.Message{Name: "Added", Args: []any{points}}); err != nil {
		t.Fatal(err)
	}
}

// idle fails the test if the board applies a call in the next 20 milliseconds.
func (b *board) idle(t *testing.T) {
	t.Helper()
	select {
	case call := <-b.calls:
		t.Fatalf("the ended view applied %+v", call)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestActorSystem_Broadcast_reachesViewsOfAllConnections(t *testing.T) {
	a := newArena(t)
	other := native.NewConn(a.sys, keepReply)
	defer other.Close()
	b1, b2 := newBoard(), newBoard()
	a.open(t, "lv:1", b1)
	arena{sys: a.sys, conn: other, in: collect(other)}.open(t, "lv:1", b2)

	a.score(t, 5)
	want := actorsys.Message{Name: "Added", Args: []any{5}}
	for n, b := range []*board{b1, b2} {
		if got := b.applied(t); !reflect.DeepEqual(got, want) {
			t.Errorf("board %d applied %+v; want %+v", n+1, got, want)
		}
	}
}

func TestActorSystem_Broadcast_afterViewEnd(t *testing.T) {
	cases := map[string]struct {
		// end ends the view of b and returns the view that replaces it, if one does.
		end func(t *testing.T, a arena, b *board) *board
	}{
		"its session closes": {func(_ *testing.T, a arena, _ *board) *board {
			a.conn.CloseSession("lv:1")
			return nil
		}},
		"its connection closes": {func(_ *testing.T, a arena, _ *board) *board {
			a.conn.Close()
			return nil
		}},
		"its view crashes": {func(_ *testing.T, a arena, b *board) *board {
			b.breaks = true
			a.conn.Deliver(eventOf("lv:1"))
			return nil
		}},
		"a rejoin replaces it": {func(t *testing.T, a arena, _ *board) *board {
			replacement := newBoard()
			a.open(t, "lv:1", replacement)
			return replacement
		}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			a := newArena(t)
			b := newBoard()
			a.open(t, "lv:1", b)
			a.score(t, 1)
			b.applied(t)
			old := b.PID()
			replacement := c.end(t, a, b)
			// NOTE: An ended view refuses every message, so the broadcasts below cannot show that the system removed it.
			test.AssertEventually(t, func() bool { return a.sys.Subscribe(bus.NewTopic(scores, nil), old) != nil }, "the ended view's removal")
			a.score(t, 2)
			if replacement != nil {
				if got := replacement.applied(t); got.Args[0] != 2 {
					t.Fatalf("the view that replaced it applied %+v; want the call with 2", got)
				}
			}
			b.idle(t)
		})
	}
}

func TestActorSystem_Subscribe_errorForEndedView(t *testing.T) {
	a := newArena(t)
	b := newBoard()
	a.open(t, "lv:1", b)
	b.breaks = true
	a.conn.Deliver(eventOf("lv:1"))
	old := b.PID()
	test.AssertEventually(t, func() bool { return a.sys.Subscribe(bus.NewTopic(scores, nil), old) != nil }, "the crashed view's removal")

	err := livectx.Subscribe(b.lv, bus.NewTopic(scores, nil), b.PID())

	if err == nil || !strings.HasPrefix(err.Error(), "native: subscribe: no process ") {
		t.Fatalf("Subscribe of the crashed view returned %v; want the error of a view that is gone", err)
	}
	a.score(t, 2)
	b.idle(t)
}

func TestActorSystem_Broadcast_dropsForFullViewAlone(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	a := newArena(t)
	busy, idle := newBoard(), newBoard()
	busy.hold = make(chan struct{})
	a.open(t, "lv:busy", busy)
	a.open(t, "lv:idle", idle)
	a.conn.Deliver(eventOf("lv:busy"))
	<-busy.entered // the busy view reads no further message

	for n := range 64 {
		a.score(t, n)
		idle.applied(t)
	}
	a.score(t, 64) // the mailbox of the busy view is full
	if got := idle.applied(t); got.Args[0] != 64 {
		t.Fatalf("the idle view applied %+v; want the call with 64", got)
	}
	const warning = "native: warning: mailbox full on lv:busy, dropping the message Added"
	if !strings.Contains(logged.String(), warning) {
		t.Errorf("the log lacks %q:\n%s", warning, logged.String())
	}

	close(busy.hold)
	for n := range 64 {
		if got := busy.applied(t); got.Args[0] != n {
			t.Fatalf("the busy view applied %+v as call %d; want the call with %d", got, n+1, n)
		}
	}
	a.score(t, 65)
	if got := busy.applied(t); got.Args[0] != 65 {
		t.Fatalf("after it caught up, the busy view applied %+v; want the call with 65, since its full mailbox dropped 64", got)
	}
}
