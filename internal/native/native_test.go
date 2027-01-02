// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package native_test

import (
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/message"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/test"
)

// page is a configurable test view that records mounts and their context.
// It can block or fail a mount, return a supplied tree, or wait for
// context cancellation in a client event handler.
type page struct {
	mu      sync.Mutex
	urls    []string
	lv      livectx.Ctx
	inUse   atomic.Int32
	gate    chan struct{} // non-nil: OnMount waits until closed
	panics  bool
	warns   bool // OnMount warns once
	err     error
	tree    *tree.Tree
	wait    bool                  // wait for context cancellation in HandleClientEvent
	entered chan struct{}         // signal entry to HandleClientEvent
	infos   chan actorsys.Message // receive forwarded actor messages
}

func (p *page) New() (any, error) { return p, nil }

func (p *page) OnMount(lv livectx.Ctx, params livectx.Params) error {
	p.inUse.Add(1)
	defer p.inUse.Add(-1)
	if p.gate != nil {
		<-p.gate
	}
	if p.panics {
		panic("scripted page panic")
	}
	if p.warns {
		lv.Warn("scripted page warning")
	}
	p.mu.Lock()
	p.urls = append(p.urls, params.URL.String())
	p.lv = lv
	p.mu.Unlock()
	return p.err
}

func (p *page) Render(livectx.Ctx, any) (*tree.Tree, error) {
	t := p.tree
	if t == nil {
		t = tree.New([]string{"<p>x</p>"})
	}
	return t, nil
}

func (p *page) HandleClientEvent(lv livectx.Ctx, state any, _ event.ClientEvent) (any, error) {
	if p.entered != nil {
		select {
		case p.entered <- struct{}{}:
		default:
		}
	}
	if p.wait {
		<-lv.Done()
	}
	return state, nil
}

func (p *page) HandleActorMessage(_ livectx.Ctx, state any, e event.ActorMessage) (any, error) {
	if p.infos != nil {
		p.infos <- e.Message
	}
	return state, nil
}

func (p *page) joins() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.urls)
}

// mountCtx is the Ctx the last mount received.
func (p *page) mountCtx() livectx.Ctx {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lv
}

// joinOf addresses a join the way the socket does.
func joinOf(topic, joinRef, ref string, j event.Join) message.JoinMessage {
	return message.NewEnvelope(topic, joinRef, ref, j)
}

// eventOf addresses a client event on topic, without refs.
func eventOf(topic string) message.AnyMessage {
	return message.NewMessage(topic, "", "", event.ClientEvent{})
}

// inbox collects a connection's replies as they arrive.
type inbox struct {
	mu      sync.Mutex
	replies []message.Reply
}

// collect drains the connection's replies into an inbox, as the socket's
// side does.
func collect(c *native.Conn[message.Reply]) *inbox {
	in := &inbox{}
	go func() {
		for r := range c.Replies() {
			in.mu.Lock()
			in.replies = append(in.replies, r)
			in.mu.Unlock()
		}
	}()
	return in
}

func (in *inbox) got() []message.Reply {
	in.mu.Lock()
	defer in.mu.Unlock()
	return append([]message.Reply(nil), in.replies...)
}

// keepReply preserves the reply so tests can inspect its effects.
func keepReply(r message.Reply) (message.Reply, error) { return r, nil }

// newConnOn returns a connection on the system.
func newConnOn(sys *native.ActorSystem) *native.Conn[message.Reply] {
	return newConnWith(sys, keepReply)
}

// newConnWith returns a connection whose debug events go to the subscribers of their topics in the system.
func newConnWith(sys *native.ActorSystem, encode native.EncodeFn[message.Reply]) *native.Conn[message.Reply] {
	return native.NewConn(sys, encode, func(view actorsys.PID, m actorsys.Message) {
		_ = sys.Broadcast(eventlog.NewViewDebugTopic(view).Address(), m)
	}, func(view, subscriber actorsys.PID) {
		_ = sys.Subscribe(eventlog.NewViewDebugTopic(view), subscriber)
	})
}

func newConn(t *testing.T) (*native.Conn[message.Reply], *inbox) {
	t.Helper()
	c := newConnOn(native.NewActorSystem())
	return c, collect(c)
}

// TestOneProcessRepliesInDeliveryOrder checks ordered replies from one
// process, with the join reply before every event reply.
func TestOneProcessRepliesInDeliveryOrder(t *testing.T) {
	c, in := newConn(t)
	defer c.Close()

	c.Spawn(interpreter.New(&page{}), joinOf("t", "1", "1", event.Join{View: "p", Route: "p"}))
	const n = 50
	for i := range n {
		c.Deliver(message.NewMessage("t", "1", strconv.Itoa(100+i), event.ClientEvent{}))
	}

	test.AssertEventually(t, func() bool { return len(in.got()) == n+1 }, "all replies")
	got := in.got()
	if _, ok := got[0].Effects[0].(effect.Render); !ok || got[0].Ref != "1" {
		t.Fatalf("first reply is not the join's: %+v", got[0])
	}
	for i, r := range got[1:] {
		if _, ok := r.Effects[0].(effect.Morph); !ok || r.Ref != strconv.Itoa(100+i) {
			t.Fatalf("reply %d out of order: %+v", i, r)
		}
	}
}

// TestDeliverDoesNotWaitForHandle checks that message delivery returns
// while the mount callback is blocked.
func TestDeliverDoesNotWaitForHandle(t *testing.T) {
	p := &page{gate: make(chan struct{})}
	c, _ := newConn(t)
	defer c.Close()

	c.Spawn(interpreter.New(p), joinOf("t", "", "", event.Join{View: "p", Route: "p"}))
	test.AssertEventually(t, func() bool { return p.inUse.Load() == 1 }, "the join to start")

	returned := make(chan struct{})
	go func() {
		c.Deliver(eventOf("t"))
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("Deliver blocked while Handle was running")
	}
	close(p.gate)
}

// TestDeliverAfterCloseSessionDrops checks that delivery after leave produces no reply.
func TestDeliverAfterCloseSessionDrops(t *testing.T) {
	c, in := newConn(t)
	defer c.Close()

	c.Spawn(interpreter.New(&page{}), joinOf("t", "", "", event.Join{View: "p", Route: "p"}))
	test.AssertEventually(t, func() bool { return len(in.got()) == 1 }, "the join's reply")

	c.CloseSession("t")
	c.Deliver(eventOf("t"))
	time.Sleep(50 * time.Millisecond)
	if got := len(in.got()); got != 1 {
		t.Fatalf("%d replies, want the join's alone", got)
	}
}

// TestCloseIsIdempotent checks that repeated Close calls complete safely.
func TestCloseIsIdempotent(t *testing.T) {
	c, _ := newConn(t)

	c.Close()
	c.Close()
}

// TestCloseEndsTheReplies checks that closing a connection eventually
// closes the reply channel after its workers stop.
func TestCloseEndsTheReplies(t *testing.T) {
	c := newConnOn(native.NewActorSystem())
	c.Spawn(interpreter.New(&page{}), joinOf("t", "", "", event.Join{View: "p", Route: "p"}))
	c.Close()

	ended := make(chan struct{})
	go func() {
		for range c.Replies() {
		}
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("Close left the replies open")
	}
}

// TestCrashedMountRepliesWithACrashAndGoesDead checks that a mount panic
// returns a Crash effect and prevents replies to later events.
func TestCrashedMountRepliesWithACrashAndGoesDead(t *testing.T) {
	c, in := newConn(t)
	defer c.Close()

	c.Spawn(interpreter.New(&page{panics: true}), joinOf("t", "7", "7", event.Join{View: "p", Route: "p"}))
	test.AssertEventually(t, func() bool { return len(in.got()) == 1 }, "the crash")
	r := in.got()[0]
	if _, ok := r.Effects[0].(effect.Crash); !ok || r.Topic != "t" || r.JoinRef != "7" {
		t.Fatalf("replied %+v, want a crash on t with join ref 7", r)
	}

	c.Deliver(eventOf("t"))
	time.Sleep(50 * time.Millisecond)
	if got := len(in.got()); got != 1 {
		t.Fatalf("a dead process replied: %d replies", got)
	}
}

// TestAPanicInTheLoopCrashesTheProcess checks the topic and join ref of an
// internal crash. A nil interpreter makes Handle panic outside its recover.
// The connection stays open because closing it would close the nil
// interpreter.
func TestAPanicInTheLoopCrashesTheProcess(t *testing.T) {
	c, in := newConn(t)
	c.Spawn(nil, joinOf("t", "7", "7", event.Join{View: "p", Route: "p"}))
	test.AssertEventually(t, func() bool { return len(in.got()) == 1 }, "the crash")
	r := in.got()[0]
	crash, ok := r.Effects[0].(effect.Crash)
	if !ok || crash.Report.Phase != interpreter.PhaseInternal || r.Topic != "t" || r.JoinRef != "7" {
		t.Fatalf("replied %+v, want an internal crash on t with join ref 7", r)
	}
}

// TestJoinRepliesWithTheRenderedTree checks the rendered tree and the
// join's topic and reference values in the reply.
func TestJoinRepliesWithTheRenderedTree(t *testing.T) {
	p := &page{tree: tree.New([]string{"<h1>hi</h1>"})}
	c, in := newConn(t)
	defer c.Close()

	c.Spawn(interpreter.New(p), joinOf("t", "4", "4", event.Join{View: "p", Route: "p", URL: "http://x/hello"}))
	test.AssertEventually(t, func() bool { return len(in.got()) == 1 }, "the join's reply")
	r := in.got()[0]
	rendered, ok := r.Effects[0].(effect.Render)
	if !ok || r.JoinRef != "4" || r.Ref != "4" {
		t.Fatalf("replied %+v, want the rendered tree under join ref 4 and ref 4", r)
	}
	if got := string(rendered.Tree.MarshalHTML()); got != "<h1>hi</h1>" {
		t.Fatalf("rendered %q", got)
	}
	if p.joins() != 1 || p.urls[0] != "/hello" {
		t.Fatalf("page joined %d times with %v", p.joins(), p.urls)
	}
}

// TestLeaveUnblocksAHandler checks that leave cancels the process context.
// A handler waiting on that context then returns, allowing the worker
// to produce its reply.
func TestLeaveUnblocksAHandler(t *testing.T) {
	p := &page{wait: true, entered: make(chan struct{}, 1)}
	c, in := newConn(t)
	defer c.Close()

	c.Spawn(interpreter.New(p), joinOf("t", "4", "4", event.Join{View: "p", Route: "p", URL: "http://x/hello"}))
	test.AssertEventually(t, func() bool { return len(in.got()) == 1 }, "the join's reply")
	c.Deliver(message.NewMessage("t", "4", "5", event.ClientEvent{}))
	<-p.entered
	if p.mountCtx().Err() != nil {
		t.Fatal("the Ctx ended before the leave")
	}
	c.CloseSession("t")
	test.AssertEventually(t, func() bool { return len(in.got()) == 2 }, "the handler to return")
}

// TestCloseUnblocksAHandler checks that connection closure releases a waiting handler.
func TestCloseUnblocksAHandler(t *testing.T) {
	p := &page{wait: true, entered: make(chan struct{}, 1)}
	c, in := newConn(t)

	c.Spawn(interpreter.New(p), joinOf("t", "4", "4", event.Join{View: "p", Route: "p", URL: "http://x/hello"}))
	test.AssertEventually(t, func() bool { return len(in.got()) == 1 }, "the join's reply")
	c.Deliver(message.NewMessage("t", "4", "5", event.ClientEvent{}))
	<-p.entered
	c.Close()
	test.AssertEventually(t, func() bool { return len(in.got()) == 2 }, "the handler to return")
}

// TestSpawnReplacesTheProcessOnRejoin checks that a rejoin mounts a fresh process.
func TestSpawnReplacesTheProcessOnRejoin(t *testing.T) {
	p1, p2 := &page{}, &page{}
	c, in := newConn(t)
	defer c.Close()

	c.Spawn(interpreter.New(p1), joinOf("t", "", "", event.Join{View: "p", Route: "p"}))
	test.AssertEventually(t, func() bool { return p1.joins() == 1 }, "the first join")
	c.Spawn(interpreter.New(p2), joinOf("t", "", "", event.Join{View: "p", Route: "p"}))
	test.AssertEventually(t, func() bool { return p2.joins() == 1 }, "the second join")

	if p1.joins() != 1 {
		t.Fatalf("the replaced process's page joined %d times", p1.joins())
	}
	test.AssertEventually(t, func() bool { return len(in.got()) == 2 }, "both replies")
}

// TestDeliverToUnknownTopicDrops checks that an unregistered topic needs no receiver.
func TestDeliverToUnknownTopicDrops(t *testing.T) {
	c, _ := newConn(t)
	defer c.Close()

	if c.Deliver(eventOf("nowhere")) {
		t.Fatal("Deliver queued a message for an unknown topic")
	}
}

// crashReport returns the crash report of an OnDown message, or nil.
func crashReport(m actorsys.Message) *effect.CrashReport {
	if m.Name != "OnDown" || len(m.Args) != 1 {
		return nil
	}
	crash, _ := m.Args[0].(*effect.CrashReport)
	return crash
}

func TestConn_Spawn_debugSubscriberGetsCrashReport(t *testing.T) {
	c, _ := newConn(t)
	defer c.Close()

	subscriber := &page{infos: make(chan actorsys.Message, 1)}
	c.Spawn(interpreter.New(subscriber), joinOf("m", "1", "1", event.Join{View: "m", Route: "m"}))
	c.Spawn(interpreter.New(&page{panics: true}), joinOf("t", "2", "2", event.Join{View: "p", Route: "p"}), "m")
	select {
	case m := <-subscriber.infos:
		if crash := crashReport(m); crash == nil || !strings.Contains(crash.Message, "scripted page panic") {
			t.Fatalf("the subscriber got %+v, want OnDown with t's crash report", m)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the subscriber got no OnDown message")
	}
}

func TestConn_Spawn_debugSubscriberGetsWarnings(t *testing.T) {
	c, _ := newConn(t)
	defer c.Close()

	subscriber := &page{infos: make(chan actorsys.Message, 1)}
	c.Spawn(interpreter.New(subscriber), joinOf("m", "1", "1", event.Join{View: "m", Route: "m"}))
	c.Spawn(interpreter.New(&page{warns: true}), joinOf("t", "2", "2", event.Join{View: "p", Route: "p"}), "m")
	select {
	case m := <-subscriber.infos:
		if m.Name != "OnWarn" || len(m.Args) != 1 {
			t.Fatalf("the subscriber got %+v, want OnWarn", m)
		}
		if list, _ := m.Args[0].([]effect.Warning); len(list) != 1 || list[0].Message != "scripted page warning" {
			t.Fatalf("the subscriber got %+v, want t's warning", m)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the subscriber got no warnings")
	}
}

// TestAPanicWhileEncodingCrashesTheProcess requires an encoder panic to
// become the replying process's internal crash, replacing its reply in the
// outbox and reporting the failure to its subscriber.
func TestAPanicWhileEncodingCrashesTheProcess(t *testing.T) {
	c := newConnWith(native.NewActorSystem(), func(r message.Reply) (message.Reply, error) {
		if _, ok := r.Effects[0].(effect.Render); ok && r.Topic == "t" {
			panic("encoder panic")
		}
		return r, nil
	})
	in := collect(c)
	defer c.Close()

	subscriber := &page{infos: make(chan actorsys.Message, 1)}
	c.Spawn(interpreter.New(subscriber), joinOf("m", "1", "1", event.Join{View: "m", Route: "m"}))
	c.Spawn(interpreter.New(&page{}), joinOf("t", "2", "2", event.Join{View: "p", Route: "p"}), "m")
	select {
	case m := <-subscriber.infos:
		if crash := crashReport(m); crash == nil || crash.Phase != interpreter.PhaseInternal ||
			!strings.Contains(crash.Message, "encoder panic") {
			t.Fatalf("the subscriber got %+v, want t's internal crash", m)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the subscriber got no OnDown message")
	}
	test.AssertEventually(t, func() bool {
		for _, r := range in.got() {
			if crash, ok := r.Effects[0].(effect.Crash); ok && r.Topic == "t" && crash.Report.Phase == interpreter.PhaseInternal {
				return true
			}
		}
		return false
	}, "t's crash reply")
}

func TestConn_Deliver_neverWaitsForBusyProcess(t *testing.T) {
	const events = 1000
	p := &page{gate: make(chan struct{})}
	c, in := newConn(t)
	defer c.Close()

	c.Spawn(interpreter.New(p), joinOf("t", "", "", event.Join{View: "p", Route: "p"}))
	test.AssertEventually(t, func() bool { return p.inUse.Load() == 1 }, "the join to start")

	done := make(chan struct{})
	go func() {
		for i := range events {
			c.Deliver(message.NewMessage("t", "", strconv.Itoa(i), event.ClientEvent{}))
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Deliver waits for the busy process")
	}
	close(p.gate)
	test.AssertEventually(t, func() bool { return len(in.got()) == events+1 }, "the replies to the join and every event")
	for i, r := range in.got()[1:] {
		if r.Ref != strconv.Itoa(i) {
			t.Fatalf("reply %d answers event %s; want the events in their order", i, r.Ref)
		}
	}
}
