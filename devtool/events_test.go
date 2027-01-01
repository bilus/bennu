package devtool_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/bilus/bennu/devtool"
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/pkg/bus"
)

func TestDevtools_eventRows_indentsActorsAlone(t *testing.T) {
	process := func(id uint64) bus.PID { return bus.PID{Node: "n", ID: id} }
	entry := func(id bus.EventID, cause bus.Cause) eventlog.Entry {
		return eventlog.Entry{ID: id, Cause: cause, Start: time.Now(), Process: "p", Name: "Method"}
	}
	page, actor, otherPage := process(1), process(2), process(3)
	click := bus.EventID{Process: page, Number: 1}
	call := bus.EventID{Process: actor, Number: 1}
	selfCast := bus.EventID{Process: actor, Number: 2}
	broadcast := bus.Cause{}.Next(bus.EventID{Process: otherPage, Number: 1})
	received := bus.EventID{Process: page, Number: 2}
	ownCast := bus.EventID{Process: page, Number: 3}
	fromClick := bus.Cause{}.Next(click)

	got := devtool.CalledRows("",
		eventlog.CastEntry{Entry: entry(ownCast, broadcast.Next(received)), Args: ""},
		eventlog.CastEntry{Entry: entry(received, broadcast), Args: ""},
		eventlog.CastEntry{Entry: entry(selfCast, fromClick.Next(call)), Args: ""},
		eventlog.ClientEventEntry{Entry: entry(click, bus.Cause{}), ValueAttrs: nil},
		eventlog.CallEntry{Entry: entry(call, fromClick), Args: "", Reply: ""},
	)

	if want := []bool{false, false, true, false, true}; !slices.Equal(got, want) {
		t.Fatalf("the indented rows are %v; want %v", got, want)
	}
}

func TestDevtools_eventRows_indentsUnderShownRowsAlone(t *testing.T) {
	click := eventlog.ClientEventEntry{Entry: entryOf("Save", 1, bus.Cause{}), ValueAttrs: nil}
	call := eventlog.CallEntry{Entry: entryOf("Rename", 2, bus.Cause{}.Next(click.ID)), Args: "", Reply: ""}
	for filter, want := range map[string][]bool{
		"":       {true, false},
		"rename": {false},
	} {
		if got := devtool.CalledRows(filter, call, click); !slices.Equal(got, want) {
			t.Errorf("with the filter %q, the indented rows are %v; want %v", filter, got, want)
		}
	}
}

func TestEventDetails_fieldsOfEachType(t *testing.T) {
	start := time.Date(2027, time.January, 1, 20, 41, 7, 250_000_000, time.UTC)
	plain := entryOf("Save", 1, bus.Cause{})
	plain.Start = start
	failed := entryOf("Save", 1, bus.Cause{}.Next(bus.EventID{Process: bus.PID{Node: "n", ID: 2}, Number: 7}))
	failed.Start, failed.Duration, failed.RenderDuration, failed.Err = start, 3*time.Millisecond, time.Millisecond, "no title"
	for name, tt := range map[string]struct {
		entry eventlog.Loggable
		want  string
	}{
		"client values": {
			eventlog.ClientEventEntry{Entry: plain, ValueAttrs: []effect.Attr{effect.NewAttr("done", ""), effect.NewAttr("title", "Milk")}},
			"id=n.1/1 pid=n.1 process=p name=Save start=20:41:07.250 values.done= values.title=Milk handler=0.0 ms",
		},
		"reply": {
			eventlog.CallEntry{Entry: plain, Args: "[4]", Reply: "{ID:4}"},
			"id=n.1/1 pid=n.1 process=p name=Save start=20:41:07.250 args=[4] reply={ID:4} handler=0.0 ms",
		},
		"cause and error": {
			eventlog.CastEntry{Entry: failed, Args: ""},
			"id=n.1/1 pid=n.1 process=p name=Save start=20:41:07.250 cause=n.2/7 origin=n.2/7 handler=3.0 ms render=1.0 ms error=no title",
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := devtool.DetailsText(tt.entry); got != tt.want {
				t.Fatalf("the details are %q; want %q", got, tt.want)
			}
		})
	}
}

// entryOf returns the entry of event 1 of the process with the ID.
func entryOf(name string, process uint64, cause bus.Cause) eventlog.Entry {
	id := bus.EventID{Process: bus.PID{Node: "n", ID: process}, Number: 1}
	return eventlog.Entry{ID: id, Cause: cause, Start: time.Now(), Process: "p", Name: name}
}

func TestDevtools_OnCast_keepsLast1000Events(t *testing.T) {
	names := devtool.ListedNames(newCasts(0, 1001)...)
	if len(names) != 1000 || names[0] != "Cast1000" || names[999] != "Cast1" {
		t.Fatalf("devtools lists %d events, %s to %s; want Cast1000 to Cast1", len(names), names[0], names[len(names)-1])
	}
}

func TestDevtools_TogglePause_keepsLast1000Events(t *testing.T) {
	for name, tt := range map[string]struct {
		during      uint64 // the number of casts during the pause, after 900 before it
		first, last string
	}{
		"all fit":            {during: 100, first: "Cast999", last: "Cast0"},
		"old events dropped": {during: 300, first: "Cast1199", last: "Cast200"},
		"new events alone":   {during: 1500, first: "Cast2399", last: "Cast1400"},
	} {
		t.Run(name, func(t *testing.T) {
			names := devtool.ListedNamesAfterPause(newCasts(0, 900), newCasts(900, tt.during))
			if len(names) != 1000 || names[0] != tt.first || names[len(names)-1] != tt.last {
				t.Fatalf("devtools lists %d events, %s to %s; want 1000, %s to %s",
					len(names), names[0], names[len(names)-1], tt.first, tt.last)
			}
		})
	}
}

// newCasts returns count casts with the names CastN, where N starts at first.
func newCasts(first, count uint64) []eventlog.CastEntry {
	casts := make([]eventlog.CastEntry, 0, count)
	for n := first; n < first+count; n++ {
		casts = append(casts, eventlog.CastEntry{Entry: entryOf(fmt.Sprintf("Cast%d", n), n, bus.Cause{}), Args: ""})
	}
	return casts
}
