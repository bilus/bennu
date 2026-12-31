package interpreter_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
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

func (p timedPage) Mount(livectx.Ctx) (any, error) {
	time.Sleep(handlerRuns)
	return p, nil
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

func (timedPage) HandleServerEvent(_ livectx.Ctx, state any, _ event.ServerEvent) (any, error) {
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
func joined(t *testing.T) (*interpreter.Interpreter, *[]eventlog.Entry) {
	t.Helper()
	var entries []eventlog.Entry
	page := new(timedPage)
	s := interpreter.New(page, interpreter.WithEventLog(func(e eventlog.Entry) { entries = append(entries, e) }))
	page.closing = s.Close
	self := actorsys.PID{Node: "n", ID: 7}
	if _, dead := s.Handle(event.Join{View: "/tasks", URL: "/tasks/4", ClientURL: "/tasks/4", Session: nil, Self: self}); dead {
		t.Fatal("the join ended the process")
	}
	return s, &entries
}

func TestWithEventLog_entryPerEvent(t *testing.T) {
	s, entries := joined(t)
	cause := bus.Cause{}.Next(bus.EventID{Process: actorsys.PID{Node: "n", ID: 3}, Number: 88})
	message := actorsys.Message{Name: "TaskRenamed", Args: []any{4, "Milk"}, Cause: cause}
	for _, e := range []event.Event{
		clientEvent(t, "Rename", map[string][]string{"id": {"4"}}),
		event.NewServerEvent("", message),
		event.NewServerEvent("", message.ExpectReply()),
		event.NewServerEvent("lv:other", 5),
	} {
		if _, dead := s.Handle(e); dead {
			t.Fatalf("%T ended the process", e)
		}
	}
	want := []struct {
		kind       eventlog.Kind
		name, args string
		cause      bus.Cause
	}{
		{eventlog.Join, "/tasks/4", "", bus.Cause{}},
		{eventlog.ClientEvent, "Rename", "", bus.Cause{}},
		{eventlog.Cast, "TaskRenamed", "[4 Milk]", cause},
		{eventlog.Call, "TaskRenamed", "[4 Milk]", cause},
		{eventlog.ServerEvent, "int", "", bus.Cause{}},
	}
	if len(*entries) != len(want) {
		t.Fatalf("the log holds %+v; want %d entries", *entries, len(want))
	}
	for n, got := range *entries {
		w := want[n]
		id := bus.EventID{Process: actorsys.PID{Node: "n", ID: 7}, Number: uint64(n + 1)}
		if got.ID != id || got.Process != "/tasks" || got.Kind != w.kind || got.Name != w.name || got.Args != w.args || got.Cause != w.cause || got.Err != "" {
			t.Errorf("entry %d = %+v; want %+v with the id %v", n+1, got, w, id)
		}
		if got.HandlerDuration < handlerRuns || got.RenderDuration < renderRuns || got.RenderDuration >= got.HandlerDuration {
			t.Errorf("entry %d: the handler took %v and the render %v; want about %v and %v", n+1, got.HandlerDuration, got.RenderDuration, handlerRuns, renderRuns)
		}
	}
	if values := (*entries)[1].ValueAttrs; len(values) != 1 || values[0].Key != "id" || values[0].Value != "4" {
		t.Errorf("the client event has the values %v; want id=4", values)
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
			if got := (*entries)[1]; got.Err != want || got.HandlerDuration < handlerRuns || got.RenderDuration != 0 {
				t.Fatalf("the entry is %+v; want the error %q, the handler's time and no render", got, want)
			}
		})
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
	var entries []eventlog.Entry
	s := interpreter.New(new(timedPage), interpreter.WithEventLog(func(e eventlog.Entry) { entries = append(entries, e) }))
	if _, dead := s.Handle(event.Join{View: "/tasks", URL: "/tasks/4", ClientURL: "/other", Session: nil}); !dead {
		t.Fatal("the join with another URL was accepted")
	}
	if len(entries) != 1 || entries[0].Name != "/tasks/4" || entries[0].Err == "" || entries[0].HandlerDuration != 0 {
		t.Fatalf("the log holds %+v; want one failed join of /tasks/4 without a mount", entries)
	}
}
