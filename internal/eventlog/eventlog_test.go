package eventlog_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/safe"
	"github.com/bilus/bennu/pkg/bus"
)

// textLogger returns a logger that writes lines without the time to the buffer.
func textLogger(level slog.Level) (*slog.Logger, *bytes.Buffer) {
	var out bytes.Buffer
	return slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{
		AddSource: false,
		Level:     level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{Key: "", Value: slog.Value{}}
			}
			return a
		},
	})), &out
}

var (
	page  = bus.PID{Node: "k3f9", ID: 7}
	actor = bus.PID{Node: "k3f9", ID: 3}
)

func rename() eventlog.ClientEventEntry {
	return eventlog.ClientEventEntry{
		Entry: eventlog.Entry{
			ID:             bus.EventID{Process: page, Number: 12},
			Start:          time.Now(),
			Process:        "/tasks",
			Name:           "Tasks.Edit:Rename",
			Duration:       3812345 * time.Nanosecond,
			RenderDuration: 800 * time.Microsecond,
		},
		ValueAttrs: []effect.Attr{effect.NewAttr("id", "4"), effect.NewAttr("title", "Oat milk")},
	}
}

func TestLoggable_Log(t *testing.T) {
	failed := rename()
	failed.Err, failed.ValueAttrs, failed.RenderDuration = "save task 4: title is empty", nil, 0
	brief := eventlog.Entry{ID: bus.EventID{Process: page, Number: 1}, Start: time.Now(), Process: "/tasks", Name: "/tasks/4", Duration: time.Millisecond}
	caused := brief
	caused.Cause = bus.Cause{
		Event:  bus.EventID{Process: actor, Number: 88},
		Origin: bus.EventID{Process: page, Number: 12},
	}
	for name, c := range map[string]struct {
		entry eventlog.Loggable
		want  string
	}{
		"client event":      {rename(), `level=DEBUG msg="client event" id=k3f9.7/12 process=/tasks name=Tasks.Edit:Rename values.id=4 values.title="Oat milk" handler=3.812ms render=800µs`},
		"failed event":      {failed, `level=ERROR msg="client event" id=k3f9.7/12 process=/tasks name=Tasks.Edit:Rename handler=3.812ms error="save task 4: title is empty"`},
		"join":              {eventlog.JoinEntry{Entry: brief}, `level=DEBUG msg=join id=k3f9.7/1 process=/tasks name=/tasks/4 handler=1ms`},
		"patch":             {eventlog.PatchEntry{Entry: brief}, `level=DEBUG msg=patch id=k3f9.7/1 process=/tasks name=/tasks/4 handler=1ms`},
		"call with a reply": {eventlog.CallEntry{Entry: brief, Args: "[4]", Reply: "{ID:4}"}, `level=DEBUG msg=call id=k3f9.7/1 process=/tasks name=/tasks/4 args=[4] reply={ID:4} handler=1ms`},
		"cast with a cause": {eventlog.CastEntry{Entry: caused, Args: "[4 Milk]"}, `level=DEBUG msg=cast id=k3f9.7/1 cause=k3f9.3/88 origin=k3f9.7/12 process=/tasks name=/tasks/4 args="[4 Milk]" handler=1ms`},
	} {
		t.Run(name, func(t *testing.T) {
			logger, out := textLogger(slog.LevelDebug)
			c.entry.Log(logger)
			if got := strings.TrimSuffix(out.String(), "\n"); got != c.want {
				t.Fatalf("the line is\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

func TestLoggable_Log_levelOfLoggerApplies(t *testing.T) {
	logger, out := textLogger(slog.LevelInfo)
	rename().Log(logger)
	if out.Len() != 0 {
		t.Fatalf("a logger at INFO wrote %s", out)
	}
}

func TestDiscard_buildsNoEntry(t *testing.T) {
	eventlog.Discard(nil, func() eventlog.Loggable {
		t.Error("Discard built the entry")
		return rename()
	})
}

func TestFormatURL(t *testing.T) {
	for _, c := range []struct{ name, url, want string }{
		{"path alone", "http://example.com/tasks/4", "/tasks/4"},
		{"query in key order", "/tasks?sort=name&page=2", "/tasks?page=2&sort=name"},
		{"several values", "/tasks?tag=a&tag=b", "/tasks?tag=[a b]"},
		{"secret", "/tasks?Access_Token=x1&page=2", "/tasks?Access_Token=[redacted]&page=2"},
		{"long value", "/tasks?q=" + strings.Repeat("a", 300), "/tasks?q=" + strings.Repeat("a", 191) + "..."},
	} {
		t.Run(c.name, func(t *testing.T) {
			u, err := url.Parse(c.url)
			if err != nil {
				t.Fatal(err)
			}
			if got := eventlog.FormatURL(u); got != c.want {
				t.Fatalf("FormatURL = %q; want %q", got, c.want)
			}
		})
	}
}

func TestClientValues(t *testing.T) {
	long := strings.Repeat("ą", 150) // 300 bytes
	method, err := event.NewMethod(livectx.PageID(), "Save")
	if err != nil {
		t.Fatal(err)
	}
	got := eventlog.ClientValues(event.NewClientEvent(method, map[string][]string{
		"title":            {"Milk"},
		"tags":             {"a", "b"},
		"Profile.Password": {"hunter2"},
		"api_token":        {"t"},
		"clientSECRET":     {"s"},
		"note":             {long},
	}))
	want := []effect.Attr{
		effect.NewAttr("Profile.Password", "[redacted]"),
		effect.NewAttr("api_token", "[redacted]"),
		effect.NewAttr("clientSECRET", "[redacted]"),
		effect.NewAttr("note", strings.Repeat("ą", 100)+"..."),
		effect.NewAttr("tags", "[a b]"),
		effect.NewAttr("title", "Milk"),
	}
	if len(got) != len(want) {
		t.Fatalf("ClientValues = %v; want %v", got, want)
	}
	for n := range want {
		if got[n] != want[n] {
			t.Errorf("value %d = %v; want %v", n, got[n], want[n])
		}
	}
}

// card is an argument that hides its number in the log.
type card struct{ number string }

func (card) LogValue() slog.Value { return slog.StringValue("card") }

// order logs its card in a group within its own group.
type order struct {
	id   int
	card card
}

func (o order) LogValue() slog.Value {
	return slog.GroupValue(slog.Int("id", o.id), slog.Group("payment", slog.Any("card", o.card)))
}

type task struct {
	ID    int
	Title string
}

func TestFormatValue(t *testing.T) {
	for want, value := range map[string]any{
		"":                               nil,
		`""`:                             "",
		"5":                              5,
		"{ID:4 Title:Milk}":              task{ID: 4, Title: "Milk"},
		"card":                           card{number: "4111"},
		strings.Repeat("x", 200) + "...": strings.Repeat("x", 300),
	} {
		if got := eventlog.FormatValue(value); got != want {
			t.Errorf("FormatValue(%v) = %q; want %q", value, got, want)
		}
	}
}

func TestFormatArgs(t *testing.T) {
	for want, args := range map[string][]any{
		"":                                     nil,
		"[4 Milk]":                             {4, "Milk"},
		"[{ID:4 Title:Milk}]":                  {task{ID: 4, Title: "Milk"}},
		"[card <nil>]":                         {card{number: "4111"}, nil},
		"[[id=4 payment=[card=card]]]":         {order{id: 4, card: card{number: "4111"}}},
		"[" + strings.Repeat("x", 199) + "...": {strings.Repeat("x", 300)},
	} {
		if got := eventlog.FormatArgs(args); got != want {
			t.Errorf("FormatArgs(%v) = %q; want %q", args, got, want)
		}
	}
}

func TestFormatError(t *testing.T) {
	panicked := safe.Run(func() error { panic("boom") })
	for want, err := range map[string]error{
		"":                            nil,
		"no such task":                errors.New("no such task"),
		"an error without text":       errors.New(""),
		"panic: boom":                 panicked,
		"save task: panic: boom (#4)": fmt.Errorf("save task: %w (#4)", panicked),
	} {
		if got := eventlog.FormatError(err); got != want {
			t.Errorf("FormatError(%v) = %q; want %q", err, got, want)
		}
	}
}
