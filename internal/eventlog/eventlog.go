// Package eventlog describes the events that pages and actors handle, for logs and devtools.
package eventlog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/safe"
	"github.com/bilus/bennu/pkg/bus"
)

// Kind is the kind of an event.
type Kind string

// The kinds of events.
const (
	Join        Kind = "join"
	ClientEvent Kind = "client event"
	Call        Kind = "call"
	Cast        Kind = "cast" // also a message of a topic
	ServerEvent Kind = "server event"
)

// Entry describes one handled event.
type Entry struct {
	ID    bus.EventID
	Cause bus.Cause //exhaustruct:optional
	Kind  Kind
	// Process is the name of the view, or of the actor's spec.
	Process string
	// Name is the method of an event or a message, the path of a join, or the type of another payload.
	Name string
	// Values holds the client's values, from ClientValues.
	Values []effect.Attr //exhaustruct:optional
	// Args holds a message's arguments, from Args.
	Args string //exhaustruct:optional
	// Reply holds the reply to a call of an actor, from Text.
	Reply string //exhaustruct:optional
	// Handler is the handler's duration; a join counts the mount and Init.
	Handler time.Duration //exhaustruct:optional
	// Render is zero when the handler failed, and for an actor.
	Render time.Duration //exhaustruct:optional
	// Err is empty for an event without a failure.
	Err string //exhaustruct:optional
}

// Log writes the entry to logger, at ERROR for a failure and at DEBUG otherwise.
func (e Entry) Log(logger *slog.Logger) {
	level := slog.LevelDebug
	if e.Err != "" {
		level = slog.LevelError
	}
	ctx := context.Background()
	if !logger.Enabled(ctx, level) {
		return
	}
	logger.LogAttrs(ctx, level, string(e.Kind), e.attrs()...)
}

// attrs returns the entry's fields for a log record, without the empty ones.
func (e Entry) attrs() []slog.Attr {
	attrs := []slog.Attr{slog.String("id", e.ID.String())}
	text := func(key, value string) {
		if value != "" {
			attrs = append(attrs, slog.String(key, value))
		}
	}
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
	values := make([]slog.Attr, 0, len(e.Values))
	for _, v := range e.Values {
		values = append(values, slog.String(v.Key, v.Value))
	}
	attrs = append(attrs, slog.Attr{Key: "values", Value: slog.GroupValue(values...)}) // slog omits an empty group
	text("args", e.Args)
	text("reply", e.Reply)
	duration("handler", e.Handler)
	duration("render", e.Render)
	text("error", e.Err)
	return attrs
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
		attrs = append(attrs, effect.NewAttr(key, valueText(e, key)))
	}
	return attrs
}

func valueText(e event.ClientEvent, key string) string {
	lower := strings.ToLower(key)
	if slices.ContainsFunc(secretWords, func(word string) bool { return strings.Contains(lower, word) }) {
		return redacted
	}
	list, _ := e.List(key)
	if len(list) == 1 {
		return limited(list[0])
	}
	return limited("[" + strings.Join(list, " ") + "]")
}

// Args returns the arguments as shortened text, or "" without arguments.
// An argument that implements [slog.LogValuer] appears as its log value.
func Args(args []any) string {
	if len(args) == 0 {
		return ""
	}
	texts := make([]string, 0, len(args))
	for _, arg := range args {
		texts = append(texts, textOf(arg))
	}
	return limited("[" + strings.Join(texts, " ") + "]")
}

// Text returns the value as shortened text, a pair of quotes for an empty text, or "" for nil.
// A value that implements [slog.LogValuer] appears as its log value.
func Text(value any) string {
	if value == nil {
		return ""
	}
	return cmp.Or(limited(textOf(value)), `""`)
}

func textOf(value any) string {
	return fmt.Sprintf("%+v", slog.AnyValue(value).Resolve().Any())
}

// ErrorText returns the error's text, or "" for nil. It leaves out the stack of a [safe.PanicError].
func ErrorText(err error) string {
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

// limited shortens text to textLimit bytes and keeps its last character whole.
func limited(text string) string {
	if len(text) <= textLimit {
		return text
	}
	return strings.ToValidUTF8(text[:textLimit], "") + "..."
}
