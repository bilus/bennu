// Package actorsys holds the types shared by actor code and the engines that run it.
package actorsys

import (
	"context"
	"fmt"
	"reflect"

	"github.com/bilus/bennu/pkg/bus"
)

// ErrNoProcess is the error of a call or cast to a PID that no process runs under.
var ErrNoProcess = bus.ErrNoProcess

// PID identifies one running process, such as a view, on any node of the application.
type PID = bus.PID

// ActorAddress tells calls and casts which actor they reach.
type ActorAddress struct {
	// PID addresses one process; it counts without a Name alone.
	PID PID
	// Name addresses whichever actor of Spec is registered under it at the time of the call.
	Name string
	Spec string
}

// TopicAddress identifies a pub/sub topic.
type TopicAddress = bus.TopicAddress

// Message names what an actor or a view shall handle, with its values, while it waits in a mailbox.
type Message struct {
	Name string
	Args []any
	// Cause identifies the event behind the message, and its origin.
	Cause bus.Cause //exhaustruct:optional
	// ResultType is the type that the caller of another node's process decodes the reply into; nil without a reply.
	ResultType reflect.Type //exhaustruct:optional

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
	// Cast queues the message for its handler without waiting.
	Cast(ctx context.Context, m Message) error
	// Deliver queues the message without waiting and reports whether the process took it.
	Deliver(m Message) bool
	// Call runs the message's handler and returns its result, or ErrNoProcess once the process has ended.
	Call(ctx context.Context, m Message) (any, error)
	// Params returns the parameter types of the named handler, and false for a process without it.
	Params(method string) ([]reflect.Type, bool)
}
