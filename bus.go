package bennu //nolint:revive // app.go holds the package comment

import "github.com/bilus/bennu/pkg/bus"

// Bus carries messages between the nodes of one application.
//
// With bus.Network over a transport, broadcasts, calls and casts also reach
// the processes of other nodes. A broadcast arrives there at most once. The
// arguments cross as JSON, so a broadcast returns an error for an argument
// without a JSON form, after the subscribers of this node took the message.
type Bus = bus.Bus

// WithBus makes the app's topics reach the other processes on b.
func WithBus(b Bus) AppOption {
	return func(o *appOptions) { o.bus = b }
}

// Registry gives each name of SpawnNamed to one process.
type Registry = bus.Registry

// WithRegistry makes the app keep its actors' names in r; without it, names hold inside this process.
func WithRegistry(r Registry) AppOption {
	return func(o *appOptions) { o.registry = r }
}
