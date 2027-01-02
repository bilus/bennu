// Code generated from BOOK.org by make tangle. DO NOT EDIT.

// Package event defines what a process receives, and routes a client event to its handler.
package event

import (
	"net/url"
	"slices"

	"github.com/bilus/bennu/internal/actorsys"
)

// Event is an interpreter input. Its implementations define the process
// message protocol.
type Event interface{ isEvent() }

// Join requests a connected view and its first tree.
// View names a registered view. View, URL and Session come from the
// verified session token: URL is the dead render's URL, and Session
// is its session map. ClientURL comes from the unsigned join payload.
// The interpreter checks ClientURL against URL before starting the
// view, so callers must supply the verified token fields separately.
type Join struct {
	View      string
	URL       string
	ClientURL string
	Session   map[string]string
	// Self is the view's own PID, for its state's Actor.
	Self actorsys.PID //exhaustruct:optional
}

// ClientEvent delivers a client's event, with the method it named and its values.
type ClientEvent struct {
	Method Method
	values map[string][]string
}

// NewClientEvent creates a client event for m, copying each list of values.
// Keys with empty lists are omitted.
func NewClientEvent(m Method, values map[string][]string) ClientEvent {
	copied := make(map[string][]string, len(values))
	for key, list := range values {
		if len(list) > 0 {
			copied[key] = slices.Clone(list)
		}
	}
	return ClientEvent{Method: m, values: copied}
}

// Value returns the last value for key and reports whether the client sent it.
func (e ClientEvent) Value(key string) (string, bool) {
	list := e.values[key]
	if len(list) == 0 {
		return "", false
	}
	return list[len(list)-1], true
}

// List returns a copy of all values for key in the order the client sent them.
// The boolean reports whether the client sent the key.
func (e ClientEvent) List(key string) ([]string, bool) {
	list := e.values[key]
	return slices.Clone(list), len(list) > 0
}

// Values returns a map from each sent key to its last value.
func (e ClientEvent) Values() map[string]string {
	last := make(map[string]string, len(e.values))
	for key := range e.values {
		last[key], _ = e.Value(key)
	}
	return last
}

// Patch asks the view to show another URL of its page, after a click on a patch link or on Back.
type Patch struct{ URL *url.URL }

// NewPatch creates a patch to the URL that the client sent.
func NewPatch(u *url.URL) Patch { return Patch{URL: u} }

// ActorMessage is a call, a cast or a topic's message for a view.
type ActorMessage struct{ Message actorsys.Message }

// NewActorMessage wraps the message as an event.
func NewActorMessage(m actorsys.Message) ActorMessage { return ActorMessage{Message: m} }

// Failure asks a process to crash for an engine failure outside the view:
// an undecodable event payload or a panic during frame handling.
// Phase identifies the failed operation.
type Failure struct {
	Phase string
	Err   error
}

// NewFailure creates a failure message with the operation's phase and error.
func NewFailure(phase string, err error) Failure { return Failure{Phase: phase, Err: err} }

func (Join) isEvent()         {}
func (ClientEvent) isEvent()  {}
func (Patch) isEvent()        {}
func (ActorMessage) isEvent() {}
func (Failure) isEvent()      {}
