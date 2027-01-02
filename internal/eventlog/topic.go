package eventlog

import (
	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/pkg/bus"
)

// ViewDebugEvents is the topic of one view for its devtools.
type ViewDebugEvents interface {
	// OnWarn reports the warnings of one event of the view.
	OnWarn(lv livectx.Ctx, warnings []effect.Warning)
	// OnDown reports the end of the view; crash is nil without a crash.
	OnDown(lv livectx.Ctx, crash *effect.CrashReport)

	// The other methods report the events of the view and of the actors in its chain.
	// Devtools ignores a message when its state has no method for it.

	OnJoin(lv livectx.Ctx, e JoinEntry)
	OnClientEvent(lv livectx.Ctx, e ClientEventEntry)
	OnPatch(lv livectx.Ctx, e PatchEntry)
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
	case PatchEntry:
		return "OnPatch"
	case CallEntry:
		return "OnCall"
	case CastEntry:
		return "OnCast"
	}
	return ""
}
