package engine_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/engine"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

// countingBus counts the topic messages and the topic subscriptions that it gets.
type countingBus struct {
	bus.Bus

	published, subscribed atomic.Int32 //exhaustruct:optional
	refuses               bool         // makes Subscribe fail
}

func (b *countingBus) Publish(to bus.TopicAddress, m bus.Message) error {
	b.published.Add(1)
	return b.Bus.Publish(to, m) //nolint:wrapcheck // the test's bus changes no error
}

func (b *countingBus) Subscribe(topic bus.Topic, deliver func(bus.Message)) (func(), error) {
	if b.refuses {
		return nil, errors.New("no connection")
	}
	b.subscribed.Add(1)
	return b.Bus.Subscribe(topic, deliver) //nolint:wrapcheck // the test's bus changes no error
}

// faulty creates a state whose connected OnMount sends its PID, waits for release and fails.
type faulty struct {
	hello

	joined  chan bus.PID
	release chan struct{}
}

type faultyState struct {
	actor.Actor

	view faulty
}

func (v faulty) New() (any, error) { return &faultyState{Actor: actor.Actor{}, view: v}, nil }

func (s *faultyState) OnMount(lv livectx.Ctx, _ livectx.Params) error {
	if !lv.Connected() {
		return nil
	}
	s.view.joined <- s.PID()
	<-s.view.release
	return errors.New("scripted fault")
}

// crashWatcher sends each crash report that it gets as a view of the devtools' kind.
type crashWatcher struct {
	hello

	reports chan *effect.CrashReport
}

func (w crashWatcher) HandleActorMessage(_ livectx.Ctx, state any, e event.ActorMessage) (any, error) {
	w.Deliver(e.Message)
	return state, nil
}

// Deliver makes the watcher a process that another node can register.
func (w crashWatcher) Deliver(m actorsys.Message) bool {
	if m.Name == "OnDown" {
		report, _ := m.Args[0].(*effect.CrashReport)
		w.reports <- report
	}
	return true
}

func (w crashWatcher) Cast(_ context.Context, m actorsys.Message) error {
	w.Deliver(m)
	return nil
}

func (crashWatcher) Call(context.Context, actorsys.Message) (any, error) {
	return nil, actorsys.ErrNoProcess
}

func (crashWatcher) Params(string) ([]reflect.Type, bool) { return nil, false }

func (crashWatcher) String() string { return "the watcher" }

func newCrashWatcher() crashWatcher {
	return crashWatcher{hello: hello{}, reports: make(chan *effect.CrashReport, 1)}
}

// gotCrash fails the test unless the watcher gets the report of the scripted fault.
func (w crashWatcher) gotCrash(t *testing.T) {
	t.Helper()
	select {
	case report := <-w.reports:
		if report == nil || !strings.Contains(report.Message, "scripted fault") {
			t.Fatalf("the watcher got %+v; want the scripted fault", report)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the watcher got no crash report")
	}
}

func TestEngine_Serve_sendsDebugEventsOverBusOnlyIfGlobal(t *testing.T) {
	for name, c := range map[string]struct {
		global, refuses, remote bool
	}{
		"local":               {global: false, refuses: false, remote: false},
		"global":              {global: true, refuses: false, remote: true},
		"global, failing bus": {global: true, refuses: true, remote: true},
	} {
		t.Run(name, func(t *testing.T) {
			transport := test.NewTransport()
			on := &countingBus{Bus: bus.Network(transport), refuses: c.refuses}
			e, err := engine.New([]byte("test secret"), time.Hour, on, bus.LocalRegistry(), 0, engine.EventSinks{Log: nil, Devtools: true, GlobalViewDebugEvents: c.global})
			if err != nil {
				t.Fatal(err)
			}
			devtools, remote := newCrashWatcher(), newCrashWatcher()
			view := faulty{hello: hello{}, joined: make(chan bus.PID, 1), release: make(chan struct{})}
			e.RegisterDevTools("devtools", devtools)
			e.RegisterView("/faulty", view, "")
			joinAll(t, e, "/faulty")

			there, err := native.NewActorSystemWith(bus.Network(transport.Peer()), bus.LocalRegistry())
			if err != nil {
				t.Fatal(err)
			}
			if err := there.Subscribe(eventlog.NewViewDebugTopic(<-view.joined), there.Register(remote)); err != nil {
				t.Fatal(err)
			}
			close(view.release)

			devtools.gotCrash(t)
			if c.remote {
				remote.gotCrash(t)
				return
			}
			if err := e.Stop(); err != nil {
				t.Fatal(err)
			}
			if published, subscribed := on.published.Load(), on.subscribed.Load(); published != 0 || subscribed != 0 {
				t.Fatalf("the bus got %d messages and %d subscriptions; want none", published, subscribed)
			}
		})
	}
}

// joinAll renders the view and joins it and its devtools over one connection.
func joinAll(t *testing.T, e *engine.Engine, name string) {
	t.Helper()
	page := "http://example.com" + name
	u, err := url.Parse(page)
	if err != nil {
		t.Fatal(err)
	}
	body, err := e.DeadRender(t.Context(), name, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	sock, sink := newFakeSocket(), newFrameSink()
	go func() { _ = e.Serve(t.Context(), sock, sink) }()
	for ref, m := range container.FindAllStringSubmatch(body, -1) {
		sock.in <- fmt.Appendf(nil, `["%d","%d","lv:%s","phx_join",{"session":%q,"static":%q,"url":%q}]`, ref, ref, m[1], m[2], m[3], page)
	}
}
