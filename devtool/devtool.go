// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package devtool

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/appoptions"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/stream"
)

// Option changes the devtools view.
type Option func(*options)

type options struct {
	events int // maximum number of listed events; zero lists none
}

// KeepEvents lists the last n events of the page and its actors in an Events tab.
// The event of an actor on another node appears when that node has KeepEvents too.
// For n below one, devtools has no such tab.
func KeepEvents(n int) Option {
	return func(o *options) { o.events = max(n, 0) }
}

// Enable adds the devtools view to each page.
func Enable(opts ...Option) bennu.AppOption {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	withView := bennu.WithDevTools(devtoolsPageTree, func(p bennu.Params) (*devtools, error) {
		return newDevtools(p.URL.String(), nil, o.events), nil
	})
	return func(app *appoptions.Options) {
		withView(app)
		app.DevtoolsEvents = o.events > 0
	}
}

// devtools holds the warnings and crash report displayed for a page.
// Open controls the panel of warnings and events; URL supplies the destination for
// its crash panel's Refresh link.
type devtools struct {
	// Warnings streams warnings with a panel limit of warningLimit rows.
	// Seen counts every warning received for the badge.
	Warnings *stream.Stream[warning]
	Seen     int
	Open     bool
	// KeepEvents limits the length of Events; zero hides the Events tab.
	KeepEvents int
	// Events holds the last events, the latest arrival first.
	Events []eventlog.Loggable
	// ShowsEvents tells whether the panel shows the events or the warnings.
	ShowsEvents bool
	// Filter selects the listed events by name.
	Filter eventFilter
	// OnlyErrors hides the events without a failure.
	OnlyErrors bool
	// Expanded is the ID of the expanded event, or empty. The event can be gone from Events.
	Expanded string
	// Crash holds the latest report, or nil.
	Crash *bennu.CrashReport
	URL   string
}

// warningLimit caps the panel's row count.
const warningLimit = 100

// warning pairs an bennu.Warning with its number among all warnings received.
type warning struct {
	n int
	bennu.Warning
}

// warningKey returns the warning's number as its stream key.
func warningKey(w warning) any { return w.n }

// newDevtools creates the state for url with an event limit; crash may be nil.
func newDevtools(url string, crash *bennu.CrashReport, events int) *devtools {
	return &devtools{Warnings: stream.New("warnings", warningKey), URL: url, Crash: crash, KeepEvents: events}
}

// Init reads the session's crash report, if present.
func (d *devtools) Init(lv bennu.Ctx) error {
	crash, ok, err := lv.LookupCrash()
	if err != nil {
		return err
	}
	if ok {
		d.Crash = &crash
	}
	return nil
}

var _ bennu.ViewEvents = (*devtools)(nil)

// OnWarn counts and streams the warnings of the page.
func (d *devtools) OnWarn(_ bennu.Ctx, warnings []bennu.Warning) {
	for _, w := range warnings {
		d.Seen++
		d.Warnings.Insert(warning{n: d.Seen, Warning: w}, stream.Limit(-warningLimit))
	}
}

// OnDown shows the crash report of the page, if it has one.
func (d *devtools) OnDown(_ bennu.Ctx, crash *bennu.CrashReport) {
	if crash != nil {
		d.Crash = crash
	}
}

// Toggle switches the panel between open and closed.
func (d *devtools) Toggle(lv bennu.Ctx) { d.Open = !d.Open }

// ListWarnings shows the warnings in the panel.
func (d *devtools) ListWarnings(lv bennu.Ctx) { d.ShowsEvents = false }

// ListEvents shows the events in the panel.
func (d *devtools) ListEvents(lv bennu.Ctx) { d.ShowsEvents = true }

// count formats Seen for the badge, including warnings beyond the panel's limit.
// It returns an empty string before the first warning.
func (d *devtools) count() string {
	if d.Seen == 0 {
		return ""
	}
	return strconv.Itoa(d.Seen)
}

// attrsText joins warning attributes as space-separated key=value pairs.
func attrsText(attrs []bennu.Attr) string {
	pairs := make([]string, 0, len(attrs))
	for _, a := range attrs {
		pairs = append(pairs, a.Key+"="+a.Value)
	}
	return strings.Join(pairs, " ")
}

// valuesText formats event values as key=value pairs in key order.
func valuesText(values map[string]string) string {
	keys := slices.Sorted(maps.Keys(values))
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, k+"="+values[k])
	}
	return strings.Join(pairs, " ")
}

// appFrames selects the application frames from a crash report.
func appFrames(r bennu.CrashReport) []bennu.StackFrame { return framesWhere(r, false) }

// libraryFrames selects the library frames from a crash report.
func libraryFrames(r bennu.CrashReport) []bennu.StackFrame { return framesWhere(r, true) }

// framesWhere selects frames whose Library field equals library.
func framesWhere(r bennu.CrashReport, library bool) []bennu.StackFrame {
	var frames []bennu.StackFrame
	for _, f := range r.Frames {
		if f.Library == library {
			frames = append(frames, f)
		}
	}
	return frames
}

// frameText formats a stack frame as function file:line:column, without the
// parts that the frame lacks.
func frameText(f bennu.StackFrame) string {
	at := fmt.Sprintf("%s:%d", f.File, f.Line)
	// Lines are 1-based but columns are 0-based (because templ counts them that
	// way). A frame with a column of 0 is therefore ambiguous. We decide to
	// treat it as a lack of column information, and omit it from the text.
	if f.Column != 0 {
		at = fmt.Sprintf("%s:%d", at, f.Column)
	}
	if f.Function == "" {
		return at
	}
	return f.Function + " " + at
}
