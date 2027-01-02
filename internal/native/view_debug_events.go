package native //nolint:revive // native.go holds the package comment

import (
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
)

func warnMessage(warnings []effect.Warning) actorsys.Message {
	return actorsys.Message{Name: "OnWarn", Args: []any{warnings}}
}

func downMessage(crash *effect.CrashReport) actorsys.Message {
	return actorsys.Message{Name: "OnDown", Args: []any{crash}}
}
