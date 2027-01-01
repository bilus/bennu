package native //nolint:revive // native.go holds the package comment

import (
	"log"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/pkg/bus"
)

// MonitorEvents is the topic of a process's warnings and of its end.
type MonitorEvents interface {
	// OnWarn reports the warnings of one event.
	OnWarn(lv livectx.Ctx, warnings []effect.Warning)
	// OnDown reports the end of the process; crash is nil without a crash.
	OnDown(lv livectx.Ctx, crash *effect.CrashReport)
}

// newMonitorTopic returns the MonitorEvents topic of the process.
func newMonitorTopic(process actorsys.PID) bus.Topic {
	return actor.NewTopic[MonitorEvents](process.String())
}

// notifyMonitors sends the message on the MonitorEvents topic of w.
func (c *Conn[T]) notifyMonitors(w *topicWorker, m actorsys.Message) {
	if c.actors == nil {
		return
	}
	// NOTE: A crash report can hold raw form values and the state, so it must not reach the bus.
	// The monitors share this connection, so no other node needs it.
	if err := c.actors.BroadcastLocalOnly(newMonitorTopic(w.self).Address(), m); err != nil {
		log.Printf("native: the monitors of %s get no %s: %v", w.topic, m.Name, err)
	}
}

func warnMessage(warnings []effect.Warning) actorsys.Message {
	return actorsys.Message{Name: "OnWarn", Args: []any{warnings}}
}

func downMessage(crash *effect.CrashReport) actorsys.Message {
	return actorsys.Message{Name: "OnDown", Args: []any{crash}}
}
