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
	return rowNames(d)
}

func rowNames(d *devtools) []string {
	var names []string
	for _, row := range d.eventRows() {
		names = append(names, row.Name)
	}
	return names
}

// ListedNamesAfterPause returns the names that devtools lists after a pause, the newest first.
// The first casts arrive before the pause and the others during it.
func ListedNamesAfterPause(before, during []eventlog.CastEntry) []string {
	d := newDevtools("", nil)
	var lv bennu.Ctx
	for _, cast := range before {
		d.OnCast(lv, cast)
	}
	d.TogglePause(lv)
	for _, cast := range during {
		d.OnCast(lv, cast)
	}
	d.TogglePause(lv)
	return rowNames(d)
}

// DetailsText returns the details of the event's expanded row as key=value pairs.
func DetailsText(e eventlog.Loggable) string { return attrsText(eventDetails(e)) }
