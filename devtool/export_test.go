package devtool

import "github.com/bilus/bennu/internal/eventlog"

// CalledRows tells for each event whether its row is indented.
func CalledRows(events ...eventlog.Loggable) []bool {
	d := newDevtools("", nil, len(events))
	d.Events = events
	var called []bool
	for _, row := range d.eventRows() {
		called = append(called, row.Called)
	}
	return called
}
