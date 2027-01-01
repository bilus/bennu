package eventlog

import (
	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/pkg/bus"
)

// PageEvents is the topic of one page: its events, and those of the actors in its chain.
type PageEvents interface {
	OnJoin(lv livectx.Ctx, e JoinEntry)
	OnClientEvent(lv livectx.Ctx, e ClientEventEntry)
	OnCall(lv livectx.Ctx, e CallEntry)
	OnCast(lv livectx.Ctx, e CastEntry)
	OnServerEvent(lv livectx.Ctx, e ServerEventEntry)
}

// NewPageTopic returns the PageEvents topic of the page.
func NewPageTopic(page bus.PID) bus.Topic { return actor.NewTopic[PageEvents](page.String()) }

// NewPageMessage returns the PageEvents message with the entry.
func NewPageMessage(entry Loggable) actorsys.Message {
	return actorsys.Message{Name: pageMethod(entry), Args: []any{entry}}
}

// pageMethod names the method of PageEvents that takes the entry.
func pageMethod(entry Loggable) string {
	switch entry.(type) {
	case JoinEntry:
		return "OnJoin"
	case ClientEventEntry:
		return "OnClientEvent"
	case CallEntry:
		return "OnCall"
	case CastEntry:
		return "OnCast"
	case ServerEventEntry:
		return "OnServerEvent"
	}
	return ""
}
