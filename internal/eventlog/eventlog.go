// Package eventlog describes the events that pages and actors handle, for logs and devtools.
package eventlog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/safe"
	"github.com/bilus/bennu/pkg/bus"
)

// Entry holds the common fields of all entry types.
type Entry struct {
	ID    bus.EventID
	Cause bus.Cause //exhaustruct:optional
	// Start is the start time of the handling.
	Start time.Time
	// Process is the name of the view, or of the actor's spec.
	Process string
	// Name is the method of an event or a message, the path of a join, the path and query of a patch, or the type of another payload.
	Name string
	// Duration is the handler's duration; a join counts the factory, OnInit, OnMount and OnParams.
	Duration time.Duration //exhaustruct:optional
	// RenderDuration is zero when the handler failed, and for an actor.
	RenderDuration time.Duration //exhaustruct:optional
	// Err is empty for an event without a failure.
	Err string //exhaustruct:optional
}

// Recorder takes the error of a handled event, nil for a success, and a function that builds its entry.
// It calls the function only when it needs the entry.
type Recorder func(err error, entry func() Loggable)

// Discard is a [Recorder] that ignores every event.
func Discard(error, func() Loggable) {}

// ShouldLog reports whether logger writes the entry of an event that ended with err.
func ShouldLog(logger *slog.Logger, err error) bool {
	return logger.Enabled(context.Background(), entryLevel(err != nil))
}

// Common returns the entry's common fields.
func (e Entry) Common() Entry { return e }

func (Entry) isLoggable() {}

// log writes the entry to logger with the message and the attributes of its type.
func (e Entry) log(logger *slog.Logger, message string, attrs ...slog.Attr) {
	level := entryLevel(e.Err != "")
	ctx := context.Background()
	if !logger.Enabled(ctx, level) {
		return
	}
	logger.LogAttrs(ctx, level, message, e.withCommonAttrs(attrs)...)
}

func entryLevel(failed bool) slog.Level {
	if failed {
		return slog.LevelError
	}
	return slog.LevelDebug
}

// withCommonAttrs returns the common attributes, with typeAttrs after the name. It omits empty common fields.
func (e Entry) withCommonAttrs(typeAttrs []slog.Attr) []slog.Attr {
	attrs := []slog.Attr{slog.String("id", e.ID.String())}
	text := func(key, value string) { attrs = append(attrs, textAttrs(key, value)...) }
	duration := func(key string, d time.Duration) {
		if d != 0 {
			attrs = append(attrs, slog.Duration(key, d.Truncate(time.Microsecond)))
		}
	}
	if e.Cause != (bus.Cause{}) {
		text("cause", e.Cause.Event.String())
		text("origin", e.Cause.Origin.String())
	}
	text("process", e.Process)
	text("name", e.Name)
	attrs = append(attrs, typeAttrs...)
	duration("handler", e.Duration)
	duration("render", e.RenderDuration)
	text("error", e.Err)
	return attrs
}

// textAttrs returns one attribute, or none for an empty value.
func textAttrs(key, value string) []slog.Attr {
	if value == "" {
		return nil
	}
	return []slog.Attr{slog.String(key, value)}
}

const redacted = "[redacted]"

// secretWords are the parts of a key that hide its value, in any letter case.
var secretWords = []string{"password", "secret", "token"}

// ClientValues returns the values of e in key order, shortened and without secrets.
// A key with password, secret or token in it hides its value.
func ClientValues(e event.ClientEvent) []effect.Attr {
	keys := slices.Sorted(maps.Keys(e.Values()))
	attrs := make([]effect.Attr, 0, len(keys))
	for _, key := range keys {
		list, _ := e.List(key)
		attrs = append(attrs, effect.NewAttr(key, valueText(key, list)))
	}
	return attrs
}

// FormatURL returns the path and the query as shortened text, without secrets, in key order.
// It hides the same values as [ClientValues].
func FormatURL(u *url.URL) string {
	query := u.Query()
	pairs := make([]string, 0, len(query))
	for _, key := range slices.Sorted(maps.Keys(query)) {
		pairs = append(pairs, key+"="+valueText(key, query[key]))
	}
	if len(pairs) == 0 {
		return truncateWithEllipsis(u.Path)
	}
	return truncateWithEllipsis(u.Path + "?" + strings.Join(pairs, "&"))
}

// valueText formats the values of the key, and hides them for a key with a secret word.
func valueText(key string, list []string) string {
	lower := strings.ToLower(key)
	if slices.ContainsFunc(secretWords, func(word string) bool { return strings.Contains(lower, word) }) {
		return redacted
	}
	if len(list) == 1 {
		return truncateWithEllipsis(list[0])
	}
	return truncateWithEllipsis("[" + strings.Join(list, " ") + "]")
}

// FormatArgs returns the arguments as shortened text, or "" without arguments.
// An argument that implements [slog.LogValuer] appears as its log value.
func FormatArgs(args []any) string {
	if len(args) == 0 {
		return ""
	}
	texts := make([]string, 0, len(args))
	for _, arg := range args {
		texts = append(texts, textOf(arg))
	}
	return truncateWithEllipsis("[" + strings.Join(texts, " ") + "]")
}

// FormatValue returns the value as shortened text, a pair of quotes for an empty text, or "" for nil.
// A value that implements [slog.LogValuer] appears as its log value.
func FormatValue(value any) string {
	if value == nil {
		return ""
	}
	return cmp.Or(truncateWithEllipsis(textOf(value)), `""`)
}

func textOf(value any) string {
	return fmt.Sprintf("%+v", resolveLogValue(slog.AnyValue(value)).Any())
}

// resolveLogValue calls LogValue on v and, as the handlers of slog do, on each value inside its groups.
func resolveLogValue(v slog.Value) slog.Value {
	v = v.Resolve()
	if v.Kind() != slog.KindGroup {
		return v
	}
	attrs := slices.Clone(v.Group())
	for i := range attrs {
		attrs[i].Value = resolveLogValue(attrs[i].Value)
	}
	return slog.GroupValue(attrs...)
}

// FormatError returns the error's text, or "" for nil. It leaves out the stack of a [safe.PanicError].
func FormatError(err error) string {
	if err == nil {
		return ""
	}
	var panicked *safe.PanicError
	if errors.As(err, &panicked) {
		return strings.ReplaceAll(err.Error(), panicked.Error(), fmt.Sprintf("panic: %v", panicked.Value))
	}
	return cmp.Or(err.Error(), "an error without text")
}

// textLimit is the longest text in bytes, without the dots of a shortened one.
const textLimit = 200

// truncateWithEllipsis shortens text to textLimit bytes and keeps its last character whole.
func truncateWithEllipsis(text string) string {
	if len(text) <= textLimit {
		return text
	}
	return strings.ToValidUTF8(text[:textLimit], "") + "..."
}
