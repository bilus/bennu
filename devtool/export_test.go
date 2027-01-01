package devtool

import (
	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/eventlog"
)

// CalledRows tells for each event that matches filter whether its row is indented.
func CalledRows(filter string, events ...eventlog.Loggable) []bool {
	d := newDevtools("", nil)
	d.Events = events
	d.Filter.Name = filter
	var called []bool
	for _, row := range d.eventRows() {
		called = append(called, row.Called)
	}
	return called
}

// ListedNames returns the names of the casts that devtools lists, the newest first.
func ListedNames(casts ...eventlog.CastEntry) []string {
	d := newDevtools("", nil)
	var lv bennu.Ctx
	for _, cast := range casts {
		d.OnCast(lv, cast)
	}
	var names []string
	for _, row := range d.eventRows() {
		names = append(names, row.Name)
	}
	return names
}

// DetailsText returns the details of the event's expanded row as key=value pairs.
func DetailsText(e eventlog.Loggable) string { return attrsText(eventDetails(e)) }
