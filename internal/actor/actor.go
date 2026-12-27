package actor

import "github.com/bilus/bennu/internal/actorsys"

// Actor marks a struct that embeds it as an actor.
type Actor struct {
	key string
	// self is the PID of the process that runs the struct; zero before Bind.
	self actorsys.PID
}

// HasActor identifies a type that is an actor, by embedding Actor.
type HasActor interface{ PID() actorsys.PID }

// Bind tells the state's embedded Actor its process; a state without an Actor stays as it is.
func Bind(state any, self actorsys.PID) {
	if b, ok := state.(interface{ bind(self actorsys.PID) }); ok {
		b.bind(self)
	}
}

// Key returns the key that the actor was started for.
func (a Actor) Key() string { return a.key }

// PID returns the process that runs the struct, or the zero PID before it runs.
func (a Actor) PID() actorsys.PID { return a.self }

func (a *Actor) bind(self actorsys.PID) { a.self = self }

func (a *Actor) setKey(key string) { a.key = key }

// keyed is an actor type with an embedded Actor.
type keyed interface{ setKey(key string) }
