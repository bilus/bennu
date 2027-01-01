package bennu //nolint:revive // app.go holds the package comment

import (
	"github.com/bilus/bennu/internal/appoptions"
	"github.com/bilus/bennu/pkg/bus"
)

// Bus sends topic messages between the processes of one application.
//
// With bus.Network over a transport, a broadcast also reaches the topic's
// subscribers in the other processes, at most once. Its arguments cross as
// JSON, so a broadcast returns an error for an argument without a JSON form,
// such as a PID, after the subscribers of this process took the message. The
// count that a broadcast returns covers this process alone. Calls and PIDs
// stay inside their process.
type Bus = bus.Bus

// WithBus makes the app's topics reach the other processes on b.
func WithBus(b Bus) AppOption {
	return func(o *appoptions.Options) { o.Bus = b }
}

// Registry gives each name of SpawnNamed to one process.
type Registry = bus.Registry

// WithRegistry makes the app keep its actors' names in r; without it, names hold inside this process.
func WithRegistry(r Registry) AppOption {
	return func(o *appoptions.Options) { o.Registry = r }
}
