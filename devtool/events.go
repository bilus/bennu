package devtool

import (
	"fmt"
	"time"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/pkg/bus"
)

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
func kindText(e bennu.Event) string {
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
