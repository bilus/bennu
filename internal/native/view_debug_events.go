package native //nolint:revive // native.go holds the package comment

import (
	"log"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/eventlog"
)

// broadcastDebugEvent sends the message on the [eventlog.ViewDebugEvents] topic of w, on this node alone.
func (c *Conn[T]) broadcastDebugEvent(w *topicWorker, m actorsys.Message) {
	if c.actors == nil {
		return
	}
	// NOTE: A crash report can hold raw form values and the state, so it must not reach the bus.
	// The subscribers share this connection, so no other node needs it.
	if err := c.actors.BroadcastLocalOnly(eventlog.NewViewDebugTopic(w.self).Address(), m); err != nil {
		log.Printf("native: the debug topic of %s gets no %s: %v", w.topic, m.Name, err)
	}
}

func warnMessage(warnings []effect.Warning) actorsys.Message {
	return actorsys.Message{Name: "OnWarn", Args: []any{warnings}}
}

func downMessage(crash *effect.CrashReport) actorsys.Message {
	return actorsys.Message{Name: "OnDown", Args: []any{crash}}
}
