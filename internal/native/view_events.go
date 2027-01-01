package native //nolint:revive // native.go holds the package comment

import (
	"log"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/pkg/bus"
)

// ViewEvents is the topic of a view's warnings and of its end.
type ViewEvents interface {
	// OnWarn reports the warnings of one event.
	OnWarn(lv livectx.Ctx, warnings []effect.Warning)
	// OnDown reports the end of the view; crash is nil without a crash.
	OnDown(lv livectx.Ctx, crash *effect.CrashReport)
}

// newViewTopic returns the ViewEvents topic of the view.
func newViewTopic(view actorsys.PID) bus.Topic {
	return actor.NewTopic[ViewEvents](view.String())
}

// notifyMonitors sends the message on the ViewEvents topic of w.
func (c *Conn[T]) notifyMonitors(w *topicWorker, m actorsys.Message) {
	if c.actors == nil {
		return
	}
	// NOTE: A crash report can hold raw form values and the state, so it must not reach the bus.
	// The monitors share this connection, so no other node needs it.
	if err := c.actors.BroadcastLocalOnly(newViewTopic(w.self).Address(), m); err != nil {
		log.Printf("native: the monitors of %s get no %s: %v", w.topic, m.Name, err)
	}
}

func warnMessage(warnings []effect.Warning) actorsys.Message {
	return actorsys.Message{Name: "OnWarn", Args: []any{warnings}}
}

func downMessage(crash *effect.CrashReport) actorsys.Message {
	return actorsys.Message{Name: "OnDown", Args: []any{crash}}
}
