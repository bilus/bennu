package devtool

import (
	"fmt"
	"slices"
	"time"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/pkg/bus"
)

// NOTE: Conn.Spawn subscribes the view to the PageEvents topic of its page.
var _ eventlog.PageEvents = (*devtools)(nil)

// OnJoin lists the join of the page.
func (d *devtools) OnJoin(_ bennu.Ctx, e eventlog.JoinEntry) { d.list(e) }

// OnClientEvent lists an event from the browser.
func (d *devtools) OnClientEvent(_ bennu.Ctx, e eventlog.ClientEventEntry) { d.list(e) }

// OnCall lists a call to the page or to an actor.
func (d *devtools) OnCall(_ bennu.Ctx, e eventlog.CallEntry) { d.list(e) }

// OnCast lists a cast to the page or to an actor.
func (d *devtools) OnCast(_ bennu.Ctx, e eventlog.CastEntry) { d.list(e) }

// OnServerEvent lists a server event other than a call or a cast.
func (d *devtools) OnServerEvent(_ bennu.Ctx, e eventlog.ServerEventEntry) { d.list(e) }

// list adds the entry and keeps the last KeepEvents entries.
func (d *devtools) list(e eventlog.Loggable) {
	d.Events = slices.Insert(d.Events, 0, e)
	d.Events = d.Events[:min(len(d.Events), d.KeepEvents)]
}

// eventRow describes one row of the event list.
type eventRow struct {
	ID, Time, Kind, Name, Duration string
	// Failed marks an event with an error.
	Failed bool
	// Called marks an actor's event whose cause and origin are in the list too.
	Called bool
}

// eventRows returns a row for each listed event, the latest arrival first.
func (d *devtools) eventRows() []eventRow {
	listed := make(map[bus.EventID]bool, len(d.Events))
	for _, e := range d.Events {
		listed[e.Common().ID] = true
	}
	rows := make([]eventRow, 0, len(d.Events))
	for _, e := range d.Events {
		entry := e.Common()
		origin := entry.Cause.Origin
		// NOTE: The list holds no origin of a message that another page's event caused.
		ofActor := entry.ID.Process != origin.Process && listed[origin]
		rows = append(rows, eventRow{
			ID:       entry.ID.String(),
			Time:     entry.Start.Format(time.TimeOnly),
			Kind:     kindText(e),
			Name:     entry.Name,
			Duration: millisecondsText(entry.Duration + entry.RenderDuration),
			Failed:   entry.Err != "",
			Called:   ofActor && listed[entry.Cause.Event],
		})
	}
	return rows
}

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
	case eventlog.ServerEventEntry:
		return "server"
	}
	return ""
}

// millisecondsText formats d with one decimal place, such as 3.8 ms.
func millisecondsText(d time.Duration) string {
	return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond))
}
