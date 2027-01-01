package devtool

import "github.com/bilus/bennu/internal/eventlog"

// CalledRows tells for each event that matches filter whether its row is indented.
func CalledRows(filter string, events ...eventlog.Loggable) []bool {
	d := newDevtools("", nil, len(events))
	d.Events = events
	d.Filter.Name = filter
	var called []bool
	for _, row := range d.eventRows() {
		called = append(called, row.Called)
	}
	return called
}

// DetailsText returns the details of the event's expanded row as key=value pairs.
func DetailsText(e eventlog.Loggable) string { return attrsText(eventDetails(e)) }
