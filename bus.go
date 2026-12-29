package bennu //nolint:revive // app.go holds the package comment

import "github.com/bilus/bennu/pkg/bus"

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
	return func(o *appOptions) { o.bus = b }
}
