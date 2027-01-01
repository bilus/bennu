package native //nolint:revive // native.go holds the package comment

import (
	"log"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
)

// broadcastDebugEvent sends the message on the [eventlog.ViewDebugEvents] topic of w.
func (c *Conn[T]) broadcastDebugEvent(w *topicWorker, m actorsys.Message) {
	if c.actors == nil {
		return
	}
	if err := c.actors.BroadcastViewDebugEvent(w.self, m); err != nil {
		log.Printf("native: %s of %s: %v", m.Name, w.topic, err)
	}
}

func warnMessage(warnings []effect.Warning) actorsys.Message {
	return actorsys.Message{Name: "OnWarn", Args: []any{warnings}}
}

func downMessage(crash *effect.CrashReport) actorsys.Message {
	return actorsys.Message{Name: "OnDown", Args: []any{crash}}
}
