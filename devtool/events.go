package devtool

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/form"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/pkg/bus"
)

// NOTE: Conn.Spawn subscribes the view to the ViewDebugEvents topic of its page.
var _ eventlog.ViewDebugEvents = (*devtools)(nil)

// OnJoin lists the join of the page.
func (d *devtools) OnJoin(_ bennu.Ctx, e eventlog.JoinEntry) { d.list(e) }

// OnClientEvent lists an event from the browser.
func (d *devtools) OnClientEvent(_ bennu.Ctx, e eventlog.ClientEventEntry) { d.list(e) }

// OnCall lists a call to the page or to an actor.
func (d *devtools) OnCall(_ bennu.Ctx, e eventlog.CallEntry) { d.list(e) }

// OnCast lists a cast to the page or to an actor.
func (d *devtools) OnCast(_ bennu.Ctx, e eventlog.CastEntry) { d.list(e) }

// list adds the entry and keeps the last eventLimit entries.
func (d *devtools) list(e eventlog.Loggable) {
	d.Events = slices.Insert(d.Events, 0, e)
	d.Events = d.Events[:min(len(d.Events), eventLimit)]
}

// eventFilter is the form above the event list.
type eventFilter struct {
	form.Form

	// Name is the text to find in the names of events, in any letter case.
	Name string `form:"name"`
}

// FilterEvents does nothing, since the form binding has already set Filter.
func (d *devtools) FilterEvents(bennu.Ctx) {}

// ToggleErrors hides or shows the events without a failure.
func (d *devtools) ToggleErrors(bennu.Ctx) { d.OnlyErrors = !d.OnlyErrors }

// ToggleEvent opens the details of the event with the id, or closes them.
func (d *devtools) ToggleEvent(_ bennu.Ctx, id string) {
	if d.Expanded == id {
		id = ""
	}
	d.Expanded = id
}

// ClearEvents removes every event from the list.
func (d *devtools) ClearEvents(bennu.Ctx) { d.Events = nil }

// shownEvents returns the events that match Filter and OnlyErrors.
func (d *devtools) shownEvents() []eventlog.Loggable {
	name := strings.ToLower(d.Filter.Name)
	var shown []eventlog.Loggable
	for _, e := range d.Events {
		entry := e.Common()
		if (entry.Err != "" || !d.OnlyErrors) && strings.Contains(strings.ToLower(entry.Name), name) {
			shown = append(shown, e)
		}
	}
	return shown
}

// eventRow describes one row of the event list.
type eventRow struct {
	ID, Time, Kind, PID, Name, Duration string
	// Failed marks an event with an error.
	Failed bool
	// Called marks an actor's event whose cause and origin have rows too.
	Called bool
	// Details holds the fields of the expanded event; it is empty for the others.
	Details []bennu.Attr
}

// eventRows returns a row for each shown event, the latest arrival first.
func (d *devtools) eventRows() []eventRow {
	shown := d.shownEvents()
	listed := make(map[bus.EventID]bool, len(shown))
	for _, e := range shown {
		listed[e.Common().ID] = true
	}
	rows := make([]eventRow, 0, len(shown))
	for _, e := range shown {
		entry := e.Common()
		origin := entry.Cause.Origin
		// NOTE: The list holds no origin of a message that another page's event caused.
		ofActor := entry.ID.Process != origin.Process && listed[origin]
		id := entry.ID.String()
		var details []bennu.Attr
		if id == d.Expanded {
			details = eventDetails(e)
		}
		rows = append(rows, eventRow{
			ID:       id,
			Time:     entry.Start.Format(time.TimeOnly),
			Kind:     kindText(e),
			PID:      pidText(entry.ID.Process),
			Name:     entry.Name,
			Duration: millisecondsText(entry.Duration + entry.RenderDuration),
			Failed:   entry.Err != "",
			Called:   ofActor && listed[entry.Cause.Event],
			Details:  details,
		})
	}
	return rows
}

// eventDetails returns the fields for the event's expanded row.
func eventDetails(e eventlog.Loggable) []bennu.Attr {
	entry := e.Common()
	var details []bennu.Attr
	add := func(key, value string) {
		if value != "" {
			details = append(details, bennu.Attr{Key: key, Value: value})
		}
	}
	add("id", entry.ID.String())
	add("pid", pidText(entry.ID.Process))
	add("process", entry.Process)
	add("name", entry.Name)
	add("start", entry.Start.Format("15:04:05.000"))
	if entry.Cause != (bus.Cause{}) {
		add("cause", entry.Cause.Event.String())
		add("origin", entry.Cause.Origin.String())
	}
	switch e := e.(type) {
	case eventlog.JoinEntry:
	case eventlog.ClientEventEntry:
		for _, v := range e.ValueAttrs {
			// NOTE: An empty value shows that the browser sent the field.
			details = append(details, bennu.Attr{Key: "values." + v.Key, Value: v.Value})
		}
	case eventlog.CallEntry:
		add("args", e.Args)
		add("reply", e.Reply)
	case eventlog.CastEntry:
		add("args", e.Args)
	}
	add("handler", millisecondsText(entry.Duration))
	if entry.RenderDuration != 0 {
		add("render", millisecondsText(entry.RenderDuration))
	}
	add("error", entry.Err)
	return details
}

// pidText formats the PID as in the text of an event's ID, such as k3f9ab2c.7.
func pidText(pid bus.PID) string { return fmt.Sprintf("%s.%d", pid.Node, pid.ID) }

// kindText names the kind of the event in one word.
func kindText(e eventlog.Loggable) string {
	switch e.(type) {
	case eventlog.JoinEntry:
		return "join"
	case eventlog.ClientEventEntry:
		return "client"
	case eventlog.CallEntry:
		return "call"
	case eventlog.CastEntry:
		return "cast"
	}
	return ""
}

// millisecondsText formats d with one decimal place, such as 3.8 ms.
func millisecondsText(d time.Duration) string {
	return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond))
}
