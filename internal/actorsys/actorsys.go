// Package actorsys holds the types shared by actor code and the engines that run it.
package actorsys

import "fmt"

// PID identifies one running process, such as a view, so an actor system can reach it.
type PID uint64

// String returns the PID in angle brackets, such as <7>.
func (p PID) String() string { return fmt.Sprintf("<%d>", uint64(p)) }

// IsZero reports whether p identifies no process.
func (p PID) IsZero() bool { return p == 0 }

// ActorAddress names one actor by its spec's name and its key.
type ActorAddress struct{ Spec, Key string }

// TopicAddress names one topic by the name of its interface type and the topic's own name.
type TopicAddress struct{ Type, Name string }

// Message names what an actor or a view shall handle, with its values, while it waits in a mailbox.
type Message struct {
	Name string
	Args []any
}

// Process lets an actor system reach whatever runs under a PID, such as a view.
type Process interface {
	// Deliver queues the message without waiting and reports whether the process took it.
	Deliver(m Message) bool
}
