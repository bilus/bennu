// Package appoptions holds the settings of an application, for bennu and its devtool package.
package appoptions

import (
	"log/slog"
	"time"

	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/pkg/bus"
)

// Options collects the settings before NewApp constructs the application.
type Options struct {
	Devtools   interpreter.View //exhaustruct:optional nil without WithDevTools
	Secret     []byte           //exhaustruct:optional nil without WithSessionSecret
	Bus        bus.Bus          // bus.Local() without WithBus
	Registry   bus.Registry     // bus.LocalRegistry() without WithRegistry
	AssetsPath string
	SocketPath string

	PageHandlerTimeout time.Duration
	EventLog           *slog.Logger //exhaustruct:optional nil without WithEventLog
	// DevtoolsEvents sends the events of pages and actors to Devtools.
	// Its state then needs the methods of eventlog.ViewDebugEvents.
	DevtoolsEvents bool //exhaustruct:optional
}
