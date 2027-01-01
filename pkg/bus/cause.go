package bus

import "fmt"

// EventID identifies one event within a process.
type EventID struct {
	Process PID `json:"process"`
	// Number counts the events of the process from 1.
	Number uint64 `json:"number"`
}

// String returns node.id/number, such as k3f9ab2c.7/12.
func (id EventID) String() string {
	return fmt.Sprintf("%s.%d/%d", id.Process.Node, id.Process.ID, id.Number)
}

// Cause identifies the event whose handler sent a message, and the original event.
// It is zero for a message from outside a handler.
type Cause struct {
	Event  EventID `json:"event"`  //exhaustruct:optional
	Origin EventID `json:"origin"` //exhaustruct:optional
}

// Next returns the cause for messages from the handler of the event id, whose own cause is c.
// With a zero c, the event id is also the origin.
func (c Cause) Next(id EventID) Cause {
	if c == (Cause{}) {
		return Cause{Event: id, Origin: id}
	}
	return Cause{Event: id, Origin: c.Origin}
}
