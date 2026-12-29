package bus

import (
	"bytes"
	"fmt"
	"strconv"
)

// PID identifies one running actor or view among all nodes of an application.
// A node is one running program; a PID stays valid in a message to another node.
type PID struct {
	// Node names the program that runs the actor or view.
	Node string //exhaustruct:optional the zero PID names no process
	// ID tells the actor or view from the others of its node.
	ID uint64 //exhaustruct:optional
}

// String returns the PID in angle brackets, such as <k3f9ab2c.7>.
func (p PID) String() string { return fmt.Sprintf("<%s.%d>", p.Node, p.ID) }

// IsZero reports whether p identifies no process.
func (p PID) IsZero() bool { return p == PID{} }

// MarshalText returns the form node.id, or no text for the zero PID.
func (p PID) MarshalText() ([]byte, error) {
	if p.IsZero() {
		return nil, nil
	}
	if p.Node == "" || p.ID == 0 {
		return nil, fmt.Errorf("bus: the PID %s lacks its node or its id", p)
	}
	return strconv.AppendUint(append([]byte(p.Node), '.'), p.ID, 10), nil
}

// UnmarshalText reads the form of MarshalText.
func (p *PID) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*p = PID{}
		return nil
	}
	dot := bytes.LastIndexByte(text, '.')
	if dot <= 0 {
		return fmt.Errorf("bus: PID %q: want node.id", text)
	}
	id, err := strconv.ParseUint(string(text[dot+1:]), 10, 64)
	if err != nil || id == 0 {
		return fmt.Errorf("bus: PID %q: want node.id with a positive id", text)
	}
	*p = PID{Node: string(text[:dot]), ID: id}
	return nil
}
