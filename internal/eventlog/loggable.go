package eventlog

import (
	"log/slog"

	"github.com/bilus/bennu/internal/effect"
)

// Loggable is an entry that writes itself to a log.
//
//sumtype:decl
type Loggable interface {
	// Log writes the entry to logger, at ERROR for a failure and at DEBUG otherwise.
	Log(logger *slog.Logger)
	// Common returns the fields common to all entry types.
	Common() Entry
	isLoggable()
}

// JoinEntry describes the first event of a page's process.
type JoinEntry struct{ Entry }

// ClientEventEntry describes an event from the browser.
type ClientEventEntry struct {
	Entry

	// ValueAttrs holds the browser's values, such as phx-value attributes and form fields, from ClientValues.
	ValueAttrs []effect.Attr
}

// PatchEntry describes a change of the page's URL by a patch link, or by Back or Forward.
type PatchEntry struct{ Entry }

// CallEntry describes a message whose sender waits for a reply.
type CallEntry struct {
	Entry

	// Args holds the arguments, from FormatArgs.
	Args string
	// Reply holds an actor's reply, from FormatValue; it is empty for a page.
	Reply string //exhaustruct:optional
}

// CastEntry describes a message without a reply, also one of a topic.
type CastEntry struct {
	Entry

	// Args holds the arguments, from FormatArgs.
	Args string
}

// Log writes the join to logger.
func (e JoinEntry) Log(logger *slog.Logger) { e.log(logger, "join") }

// Log writes the event with its values to logger.
func (e ClientEventEntry) Log(logger *slog.Logger) {
	values := make([]slog.Attr, 0, len(e.ValueAttrs))
	for _, v := range e.ValueAttrs {
		values = append(values, slog.String(v.Key, v.Value))
	}
	// NOTE: A slog handler omits an empty group.
	e.log(logger, "client event", slog.Attr{Key: "values", Value: slog.GroupValue(values...)})
}

// Log writes the patch to logger.
func (e PatchEntry) Log(logger *slog.Logger) { e.log(logger, "patch") }

// Log writes the call with its arguments, and its reply if it has one, to logger.
func (e CallEntry) Log(logger *slog.Logger) {
	e.log(logger, "call", append(textAttrs("args", e.Args), textAttrs("reply", e.Reply)...)...)
}

// Log writes the cast with its arguments to logger.
func (e CastEntry) Log(logger *slog.Logger) {
	e.log(logger, "cast", textAttrs("args", e.Args)...)
}
