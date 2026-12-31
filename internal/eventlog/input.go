package eventlog

import (
	"log/slog"

	"github.com/bilus/bennu/internal/effect"
)

// Input is one of [Join], [ClientEvent], [Call], [Cast] and [ServerEvent].
//
//sumtype:decl
type Input interface {
	// kind returns the message of the log line.
	kind() string
	// attrs returns the log attributes of this input alone.
	attrs() []slog.Attr
}

// Join is the first event of a page's process.
type Join struct{}

// ClientEvent comes from the browser.
type ClientEvent struct {
	// ValueAttrs holds the browser's values, such as phx-value attributes and form fields, from ClientValues.
	ValueAttrs []effect.Attr
}

// Call is a message whose sender waits for a reply.
type Call struct {
	// Args holds the arguments, from FormatArgs.
	Args string
	// Reply holds an actor's reply, from FormatValue; it is empty for a page.
	Reply string //exhaustruct:optional
}

// Cast is a message without a reply, also one of a topic.
type Cast struct {
	// Args holds the arguments, from FormatArgs.
	Args string
}

// ServerEvent is any other value sent to a page.
type ServerEvent struct{}

func (Join) kind() string        { return "join" }
func (ClientEvent) kind() string { return "client event" }
func (Call) kind() string        { return "call" }
func (Cast) kind() string        { return "cast" }
func (ServerEvent) kind() string { return "server event" }

func (Join) attrs() []slog.Attr { return nil }

func (e ClientEvent) attrs() []slog.Attr {
	values := make([]slog.Attr, 0, len(e.ValueAttrs))
	for _, v := range e.ValueAttrs {
		values = append(values, slog.String(v.Key, v.Value))
	}
	// NOTE: A slog handler omits an empty group.
	return []slog.Attr{{Key: "values", Value: slog.GroupValue(values...)}}
}

func (c Call) attrs() []slog.Attr {
	return append(textAttrs("args", c.Args), textAttrs("reply", c.Reply)...)
}

func (c Cast) attrs() []slog.Attr { return textAttrs("args", c.Args) }

func (ServerEvent) attrs() []slog.Attr { return nil }
