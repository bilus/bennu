package native_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/message"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

// debugSubscriber passes on the page events that it gets, and counts the ones from before its mount.
type debugSubscriber struct {
	page

	events     chan actorsys.Message
	unprepared atomic.Int32
}

func (m *debugSubscriber) Mount(livectx.Ctx) (any, error) { return m, nil }

func (m *debugSubscriber) HandleActorMessage(_ livectx.Ctx, state any, e event.ActorMessage) (any, error) {
	if state == nil {
		m.unprepared.Add(1)
	}
	if e.Message.Name == "OnJoin" { // skips the OnDown of a replaced page
		select {
		case m.events <- e.Message:
		default:
		}
	}
	return state, nil
}

// debuggedConn is a connection with the spawns of a page and of its subscriber.
type debuggedConn struct {
	*native.Conn[message.Reply]

	sys        *native.ActorSystem
	subscriber *debugSubscriber
}

func newDebuggedConn(t *testing.T, opts ...native.Option) debuggedConn {
	t.Helper()
	sys, err := native.NewActorSystemWith(bus.Local(), bus.LocalRegistry(), opts...)
	if err != nil {
		t.Fatal(err)
	}
	c := native.NewConn(sys, keepReply)
	t.Cleanup(c.Close)
	collect(c)
	subscriber := new(debugSubscriber)
	subscriber.events = make(chan actorsys.Message, 1)
	return debuggedConn{Conn: c, sys: sys, subscriber: subscriber}
}

func (c debuggedConn) spawnPage() {
	c.Spawn(interpreter.New(new(page)), joinOf("page", "", "", joinOfView("page")), "subscriber")
}

func (c debuggedConn) spawnSubscriber() {
	c.Spawn(interpreter.New(c.subscriber), joinOf("subscriber", "", "", joinOfView("subscriber")))
}

func joinOfView(name string) event.Join {
	return event.Join{View: name, URL: "http://x/", ClientURL: "http://x/", Session: nil}
}

// broadcast sends a message on the topic of the page with the PID id of the connection's node.
func (c debuggedConn) broadcast(t *testing.T, node string, id uint64) {
	t.Helper()
	topic := eventlog.NewViewDebugTopic(actorsys.PID{Node: node, ID: id})
	if err := c.sys.Broadcast(topic.Address(), actorsys.Message{Name: "OnJoin", Args: nil}); err != nil {
		t.Error(err)
	}
}

func TestConn_Spawn_subscribesToViewDebugEvents(t *testing.T) {
	spawnPage, spawnSubscriber := debuggedConn.spawnPage, debuggedConn.spawnSubscriber
	for name, tt := range map[string]struct {
		spawns []func(debuggedConn)
		page   uint64 // the ID of the page that names the topic
	}{
		"subscriber first": {spawns: []func(debuggedConn){spawnSubscriber, spawnPage}, page: 2},
		"page first":       {spawns: []func(debuggedConn){spawnPage, spawnSubscriber}, page: 1},
		"the page rejoins": {spawns: []func(debuggedConn){spawnSubscriber, spawnPage, spawnPage}, page: 3},
		// An actor can handle a message of a page after that page has joined again.
		"late event of the replaced page": {spawns: []func(debuggedConn){spawnSubscriber, spawnPage, spawnPage}, page: 2},
		"the subscriber rejoins":          {spawns: []func(debuggedConn){spawnSubscriber, spawnPage, spawnSubscriber}, page: 2},
	} {
		t.Run(name, func(t *testing.T) {
			c := newDebuggedConn(t, native.WithGlobalViewDebugEvents())
			for _, spawn := range tt.spawns {
				spawn(c)
			}
			c.broadcast(t, c.sys.RegisterView(new(listener)).Node, tt.page)
			select {
			case <-c.subscriber.events:
			case <-time.After(2 * time.Second):
				t.Fatal("the subscriber got no event of the page")
			}
		})
	}
}

func TestConn_Spawn_debugSubscriberJoinsBeforeEvents(t *testing.T) {
	c := newDebuggedConn(t, native.WithGlobalViewDebugEvents())
	node := c.sys.RegisterView(new(listener)).Node
	c.spawnPage()
	var broadcasts sync.WaitGroup
	stop := make(chan struct{})
	broadcasts.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				c.broadcast(t, node, 2) // the listener has the ID 1
			}
		}
	})
	for range 500 {
		c.spawnSubscriber()
	}
	close(stop)
	broadcasts.Wait()
	if n := c.subscriber.unprepared.Load(); n != 0 {
		t.Fatalf("the subscriber got %d events before its mount; want 0", n)
	}
}

func TestConn_Spawn_endsDebugSubscriptionsOfOldPages(t *testing.T) {
	sys, counting := newCountingSystem(t, native.WithGlobalViewDebugEvents())
	c := native.NewConn(sys, keepReply)
	defer c.Close()
	collect(c)
	c.Spawn(interpreter.New(new(page)), joinOf("subscriber", "", "", joinOfView("subscriber")))
	for range 100 {
		c.Spawn(interpreter.New(new(page)), joinOf("page", "", "", joinOfView("page")), "subscriber")
	}
	subscribed, unsubscribed := counting.subscribed.Load(), counting.unsubscribed.Load()
	if subscribed != 100 || subscribed-unsubscribed != 2 {
		t.Fatalf("100 joins of a page left %d of %d subscriptions; want those of the present page and the one before", subscribed-unsubscribed, subscribed)
	}
}

func TestConn_Spawn_subscribesAtBusOnlyWithGlobalViewDebugEvents(t *testing.T) {
	for name, tt := range map[string]struct {
		opts []native.Option
		want int32
	}{
		"without": {opts: nil, want: 0},
		"with":    {opts: []native.Option{native.WithGlobalViewDebugEvents()}, want: 1},
	} {
		t.Run(name, func(t *testing.T) {
			sys, counting := newCountingSystem(t, tt.opts...)
			c := native.NewConn(sys, keepReply)
			defer c.Close()
			collect(c)
			c.Spawn(interpreter.New(new(page)), joinOf("subscriber", "", "", joinOfView("subscriber")))
			c.Spawn(interpreter.New(new(page)), joinOf("page", "", "", joinOfView("page")), "subscriber")
			if got := counting.subscribed.Load(); got != tt.want {
				t.Fatalf("the bus got %d subscriptions; want %d", got, tt.want)
			}
		})
	}
}
