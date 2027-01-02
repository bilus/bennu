package interpreter_test

import (
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/pkg/bus"
)

// handlerRuns and renderRuns are the shortest durations of timedPage.
const (
	handlerRuns = 20 * time.Millisecond
	renderRuns  = 5 * time.Millisecond
)

// timedPage handles the event Fail with an error and Panic with a panic.
type timedPage struct{ closing func() }

func (p timedPage) New() (any, error) {
	time.Sleep(handlerRuns)
	return p, nil
}

func (timedPage) OnParams(livectx.Ctx, livectx.Params) error {
	time.Sleep(handlerRuns)
	return nil
}

func (timedPage) Render(livectx.Ctx, any) (*tree.Tree, error) {
	time.Sleep(renderRuns)
	return tree.New([]string{"<p>x</p>"}), nil
}

func (p timedPage) HandleClientEvent(lv livectx.Ctx, state any, e event.ClientEvent) (any, error) {
	time.Sleep(handlerRuns)
	switch e.Method.Key() {
	case "Fail":
		return state, errors.New("scripted failure")
	case "Panic":
		panic("scripted panic")
	case "Close":
		p.closing()
		return state, fmt.Errorf("query: %w", lv.Err())
	}
	return state, nil
}

func (timedPage) HandleActorMessage(_ livectx.Ctx, state any, _ event.ActorMessage) (any, error) {
	time.Sleep(handlerRuns)
	return state, nil
}

func clientEvent(t *testing.T, method string, values map[string][]string) event.ClientEvent {
	t.Helper()
	m, err := event.NewMethod(livectx.PageID(), method)
	if err != nil {
		t.Fatal(err)
	}
	return event.NewClientEvent(m, values)
}

// joined returns the interpreter of a joined timedPage and its log.
func joined(t *testing.T) (*interpreter.Interpreter, *[]eventlog.Loggable) {
	t.Helper()
	var entries []eventlog.Loggable
	page := new(timedPage)
	s := interpreter.New(page, interpreter.WithEventLog(func(_ error, entry func() eventlog.Loggable) { entries = append(entries, entry()) }))
	page.closing = s.Cancel
	self := actorsys.PID{Node: "n", ID: 7}
	if _, dead := s.Handle(event.Join{View: "/tasks", URL: "/tasks/4", ClientURL: "/tasks/4", Session: nil, Self: self}); dead {
		t.Fatal("the join ended the process")
	}
	return s, &entries
}

func TestWithEventLog_entryPerEvent(t *testing.T) {
	latest := time.Now()
	s, entries := joined(t)
	cause := bus.Cause{}.Next(bus.EventID{Process: actorsys.PID{Node: "n", ID: 3}, Number: 88})
	message := actorsys.Message{Name: "TaskRenamed", Args: []any{4, "Milk"}, Cause: cause}
	patched, err := url.Parse("/tasks/4?page=2")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []event.Event{
		clientEvent(t, "Rename", map[string][]string{"id": {"4"}}),
		event.NewPatch(patched),
		event.NewActorMessage(message),
		event.NewActorMessage(message.ExpectReply()),
	} {
		if _, dead := s.Handle(e); dead {
			t.Fatalf("%T ended the process", e)
		}
	}
	want := []struct {
		name  string
		cause bus.Cause
		of    func(eventlog.Entry) eventlog.Loggable
	}{
		{"/tasks/4", bus.Cause{}, func(e eventlog.Entry) eventlog.Loggable { return eventlog.JoinEntry{Entry: e} }},
		{"Rename", bus.Cause{}, func(e eventlog.Entry) eventlog.Loggable {
			return eventlog.ClientEventEntry{Entry: e, ValueAttrs: []effect.Attr{effect.NewAttr("id", "4")}}
		}},
		{"/tasks/4?page=2", bus.Cause{}, func(e eventlog.Entry) eventlog.Loggable { return eventlog.PatchEntry{Entry: e} }},
		{"TaskRenamed", cause, func(e eventlog.Entry) eventlog.Loggable { return eventlog.CastEntry{Entry: e, Args: "[4 Milk]"} }},
		{"TaskRenamed", cause, func(e eventlog.Entry) eventlog.Loggable { return eventlog.CallEntry{Entry: e, Args: "[4 Milk]"} }},
	}
	if len(*entries) != len(want) {
		t.Fatalf("the log holds %+v; want %d entries", *entries, len(want))
	}
	for n, got := range *entries {
		took := got.Common()
		w := want[n].of(eventlog.Entry{
			ID:             bus.EventID{Process: actorsys.PID{Node: "n", ID: 7}, Number: uint64(n + 1)},
			Cause:          want[n].cause,
			Start:          took.Start,
			Process:        "/tasks",
			Name:           want[n].name,
			Duration:       took.Duration,
			RenderDuration: took.RenderDuration,
		})
		if took.Start.Before(latest) {
			t.Errorf("entry %d began at %v, before the previous event ended at %v", n+1, took.Start, latest)
		}
		latest = took.Start.Add(took.Duration + took.RenderDuration)
		if !reflect.DeepEqual(got, w) {
			t.Errorf("entry %d = %+v; want %+v", n+1, got, w)
		}
		if took.Duration < handlerRuns || took.RenderDuration < renderRuns || took.RenderDuration >= took.Duration {
			t.Errorf("entry %d: the handler took %v and the render %v; want about %v and %v", n+1, took.Duration, took.RenderDuration, handlerRuns, renderRuns)
		}
	}
}

func TestWithEventLog_failedHandler(t *testing.T) {
	for method, want := range map[string]string{"Fail": "scripted failure", "Panic": "panic: scripted panic"} {
		t.Run(method, func(t *testing.T) {
			s, entries := joined(t)
			if _, dead := s.Handle(clientEvent(t, method, nil)); !dead {
				t.Fatal("the failure left the process running")
			}
			if len(*entries) != 2 {
				t.Fatalf("the log holds %+v; want the join and the event", *entries)
			}
			if got := (*entries)[1].Common(); got.Err != want || got.Duration < handlerRuns || got.RenderDuration != 0 {
				t.Fatalf("the entry is %+v; want the error %q, the handler's time and no render", got, want)
			}
		})
	}
}

// replyingPage replies to a call, and its handler goes on until the caller has changed the argument.
type replyingPage struct {
	timedPage

	changed chan struct{}
}

func (p replyingPage) HandleActorMessage(_ livectx.Ctx, state any, e event.ActorMessage) (any, error) {
	e.Message.Reply(nil, nil)
	<-p.changed
	return state, nil
}

func TestWithEventLog_callerChangesArgumentAfterReply(t *testing.T) {
	var entries []eventlog.Loggable
	page := replyingPage{timedPage: timedPage{closing: nil}, changed: make(chan struct{})}
	s := interpreter.New(page, interpreter.WithEventLog(func(_ error, entry func() eventlog.Loggable) { entries = append(entries, entry()) }))
	s.Handle(event.Join{View: "/tasks", URL: "/tasks", ClientURL: "/tasks", Session: nil})
	titles := []string{"Milk"}
	call := actorsys.Message{Name: "AddTasks", Args: []any{titles}}.ExpectReply()
	go func() {
		<-call.Result()
		titles[0] = "Bread"
		close(page.changed)
	}()
	s.Handle(event.NewActorMessage(call))
	entry, ok := entries[len(entries)-1].(eventlog.CallEntry)
	if !ok || entry.Args != "[[Milk]]" {
		t.Fatalf("the entry of the call = %+v; want the arguments [[Milk]] that the handler got", entries[len(entries)-1])
	}
}

// TestWithEventLog_closedPageIsNoFailure closes the page while a handler runs, as after a closed browser tab.
func TestWithEventLog_closedPageIsNoFailure(t *testing.T) {
	s, entries := joined(t)
	s.Handle(clientEvent(t, "Close", nil))
	if len(*entries) != 1 {
		t.Fatalf("the log holds %+v; want the join alone", *entries)
	}
}

func TestWithEventLog_rejectedJoin(t *testing.T) {
	var entries []eventlog.Loggable
	s := interpreter.New(new(timedPage), interpreter.WithEventLog(func(_ error, entry func() eventlog.Loggable) { entries = append(entries, entry()) }))
	if _, dead := s.Handle(event.Join{View: "/tasks", URL: "/tasks/4", ClientURL: "/other", Session: nil}); !dead {
		t.Fatal("the join with another URL was accepted")
	}
	if len(entries) != 1 {
		t.Fatalf("the log holds %+v; want one entry", entries)
	}
	if got := entries[0].Common(); got.Name != "/tasks/4" || got.Err == "" || got.Duration != 0 {
		t.Fatalf("the entry is %+v; want a failed join of /tasks/4 without a mount", got)
	}
}
