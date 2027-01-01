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

// eventMonitor passes on the page events that it gets, and counts the ones from before its mount.
type eventMonitor struct {
	page

	events     chan actorsys.Message
	unprepared atomic.Int32
}

func (m *eventMonitor) Mount(livectx.Ctx) (any, error) { return m, nil }

func (m *eventMonitor) HandleServerEvent(_ livectx.Ctx, state any, e event.ServerEvent) (any, error) {
	if state == nil {
		m.unprepared.Add(1)
	}
	if got, ok := e.Payload.(actorsys.Message); ok { // a Down comes from a page that rejoins
		select {
		case m.events <- got:
		default:
		}
	}
	return state, nil
}

// monitoredConn is a connection with the spawns of a page and of its monitor.
type monitoredConn struct {
	*native.Conn[message.Reply]

	sys     *native.ActorSystem
	monitor *eventMonitor
}

func newMonitoredConn(t *testing.T, opts ...native.Option) monitoredConn {
	t.Helper()
	sys, err := native.NewActorSystemWith(bus.Local(), bus.LocalRegistry(), opts...)
	if err != nil {
		t.Fatal(err)
	}
	c := native.NewConn(sys, keepReply)
	t.Cleanup(c.Close)
	collect(c)
	monitor := new(eventMonitor)
	monitor.events = make(chan actorsys.Message, 1)
	return monitoredConn{Conn: c, sys: sys, monitor: monitor}
}

func (c monitoredConn) spawnPage() {
	c.Spawn(interpreter.New(new(page)), joinOf("page", "", "", joinOfView("page")), "monitor")
}

func (c monitoredConn) spawnMonitor() {
	c.Spawn(interpreter.New(c.monitor), joinOf("monitor", "", "", joinOfView("monitor")))
}

func joinOfView(name string) event.Join {
	return event.Join{View: name, URL: "http://x/", ClientURL: "http://x/", Session: nil}
}

// broadcast sends a message on the topic of the page with the PID id of the connection's node.
func (c monitoredConn) broadcast(t *testing.T, node string, id uint64) {
	t.Helper()
	topic := eventlog.NewPageTopic(actorsys.PID{Node: node, ID: id})
	if err := c.sys.Broadcast(topic.Address(), actorsys.Message{Name: "OnJoin", Args: nil}); err != nil {
		t.Error(err)
	}
}

func TestConn_Spawn_subscribesMonitorToPageEvents(t *testing.T) {
	spawnPage, spawnMonitor := monitoredConn.spawnPage, monitoredConn.spawnMonitor
	for name, tt := range map[string]struct {
		spawns []func(monitoredConn)
		page   uint64 // the ID of the page that names the topic
	}{
		"monitor first":    {spawns: []func(monitoredConn){spawnMonitor, spawnPage}, page: 2},
		"page first":       {spawns: []func(monitoredConn){spawnPage, spawnMonitor}, page: 1},
		"the page rejoins": {spawns: []func(monitoredConn){spawnMonitor, spawnPage, spawnPage}, page: 3},
		// An actor can handle a message of a page after that page has joined again.
		"late event of the replaced page": {spawns: []func(monitoredConn){spawnMonitor, spawnPage, spawnPage}, page: 2},
		"the monitor rejoins":             {spawns: []func(monitoredConn){spawnMonitor, spawnPage, spawnMonitor}, page: 2},
	} {
		t.Run(name, func(t *testing.T) {
			c := newMonitoredConn(t, native.WithPageEvents())
			for _, spawn := range tt.spawns {
				spawn(c)
			}
			c.broadcast(t, c.sys.RegisterView(new(listener)).Node, tt.page)
			select {
			case m := <-c.monitor.events:
				if m.Name != "OnJoin" {
					t.Fatalf("the monitor got %+v; want the page's event", m)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("the monitor got no event of the page")
			}
		})
	}
}

func TestConn_Spawn_monitorJoinsBeforeEvents(t *testing.T) {
	c := newMonitoredConn(t, native.WithPageEvents())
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
		c.spawnMonitor()
	}
	close(stop)
	broadcasts.Wait()
	if n := c.monitor.unprepared.Load(); n != 0 {
		t.Fatalf("the monitor got %d events before its mount; want 0", n)
	}
}

func TestConn_Spawn_subscribesNoneWithoutPageEvents(t *testing.T) {
	c := newMonitoredConn(t)
	c.spawnMonitor()
	c.spawnPage()
	c.broadcast(t, c.sys.RegisterView(new(listener)).Node, 2)
	select {
	case m := <-c.monitor.events:
		t.Fatalf("the monitor got %+v; want no event", m)
	case <-time.After(50 * time.Millisecond):
	}
}
