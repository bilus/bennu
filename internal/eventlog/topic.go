package eventlog

import (
	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/pkg/bus"
)

// ViewDebugEvents is the topic of one view: its events, and those of the actors in its chain.
// It exists for devtools, and its messages are sent only with devtool.KeepEvents.
type ViewDebugEvents interface {
	OnJoin(lv livectx.Ctx, e JoinEntry)
	OnClientEvent(lv livectx.Ctx, e ClientEventEntry)
	OnCall(lv livectx.Ctx, e CallEntry)
	OnCast(lv livectx.Ctx, e CastEntry)
}

// NewViewDebugTopic returns the ViewDebugEvents topic of the view.
func NewViewDebugTopic(view bus.PID) bus.Topic { return actor.NewTopic[ViewDebugEvents](view.String()) }

// NewViewDebugMessage returns the ViewDebugEvents message with the entry.
func NewViewDebugMessage(entry Loggable) actorsys.Message {
	return actorsys.Message{Name: viewDebugMethod(entry), Args: []any{entry}}
}

// viewDebugMethod names the method of ViewDebugEvents that takes the entry.
func viewDebugMethod(entry Loggable) string {
	switch entry.(type) {
	case JoinEntry:
		return "OnJoin"
	case ClientEventEntry:
		return "OnClientEvent"
	case CallEntry:
		return "OnCall"
	case CastEntry:
		return "OnCast"
	}
	return ""
}
