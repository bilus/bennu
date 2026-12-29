// Package actorsys holds the types shared by actor code and the engines that run it.
package actorsys

import (
	"context"
	"errors"
	"fmt"
	"github.com/bilus/bennu/pkg/bus"
)

// ErrNoProcess is the error of a call or send to a PID that no process runs under.
var ErrNoProcess = errors.New("no process")

// PID identifies one running process, such as a view, so an actor system can reach it.
type PID uint64

// String returns the PID in angle brackets, such as <7>.
func (p PID) String() string { return fmt.Sprintf("<%d>", uint64(p)) }

// IsZero reports whether p identifies no process.
func (p PID) IsZero() bool { return p == 0 }

// MarshalJSON does not encode PID, because it can only be used locally.
func (p PID) MarshalJSON() ([]byte, error) {
	return nil, fmt.Errorf("the PID %s names no process outside its own program", p)
}

// TopicAddress identifies a pub/sub topic.
type TopicAddress = bus.TopicAddress

// Message names what an actor or a view shall handle, with its values, while it waits in a mailbox.
type Message struct {
	Name string
	Args []any

	result chan Result // nil unless the sender waits for the handler's result
}

// Result is a handler's reply and error.
type Result struct {
	Value any
	Err   error
}

// ExpectReply returns the message with room for the one result of its handler.
func (m Message) ExpectReply() Message {
	m.result = make(chan Result, 1)
	return m
}

// ExpectsReply reports whether the sender waits for the handler's result.
func (m Message) ExpectsReply() bool { return m.result != nil }

// Reply gives the handler's one result to the waiting sender.
// It panics when no sender expects a reply, and on a second reply.
func (m Message) Reply(value any, err error) {
	if m.result == nil {
		panic("actorsys: Reply to " + m.Name + ", whose sender expects no reply")
	}
	m.result <- Result{Value: value, Err: err}
	// NOTE: The close makes a second reply panic, so the buffer of ExpectReply never holds two results.
	close(m.result)
}

// Result returns the channel that receives the one reply and then closes; it is nil when no sender waits.
func (m Message) Result() <-chan Result { return m.result }

// Process lets an actor system reach whatever runs under a PID, such as a view.
type Process interface {
	// String names the process in errors and the log.
	fmt.Stringer
	// Send queues the message for its handler; an actor waits for room until ctx ends, a full view refuses.
	Send(ctx context.Context, m Message) error
	// Deliver queues the message without waiting and reports whether the process took it.
	Deliver(m Message) bool
	// Call runs the message's handler and returns its result, or ErrNoProcess once the process has ended.
	Call(ctx context.Context, m Message) (any, error)
}
