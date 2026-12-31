package devtool_test

import (
	"slices"
	"testing"
	"time"

	"github.com/bilus/bennu/devtool"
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

	got := devtool.CalledRows(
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
