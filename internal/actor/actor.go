package actor

import (
	"errors"
	"log"
	"reflect"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/pkg/bus"
)

// Actor marks a struct that embeds it as an actor.
type Actor struct {
	// self is the PID of the process that runs the struct; zero before Bind.
	self actorsys.PID
}

// HasActor identifies a type that is an actor, by embedding Actor.
type HasActor interface {
	PID() actorsys.PID
	hasActor()
}

// CallbackWitness lets a call refuse, at compile time, an actor whose OnInit or OnActorNameConflict has another signature than Actor's.
type CallbackWitness[T any] interface {
	*T
	OnInit(lv livectx.Ctx) error
	OnActorNameConflict(lv livectx.Ctx, conflict bus.NameConflict)
}

var errInitSignature = errors.New("method OnInit: its signature must be OnInit(lv bennu.Ctx) error")

// ValidateType returns an error for an actor type whose OnInit has a wrong signature.
// It accepts every type that is no actor.
func ValidateType(t reflect.Type) error {
	if t.Implements(reflect.TypeFor[HasActor]()) && !t.Implements(reflect.TypeFor[interface{ OnInit(lv livectx.Ctx) error }]()) {
		return errInitSignature
	}
	return nil
}

// NameConflictMessage returns the message that tells an actor it lost its name.
func NameConflictMessage(lost bus.NameConflict) actorsys.Message {
	return actorsys.Message{Name: nameConflictMessage, Args: []any{lost}}
}

// Bind tells the state's embedded Actor its process; a state without an Actor stays as it is.
func Bind(state any, self actorsys.PID) {
	if b, ok := state.(interface{ bind(self actorsys.PID) }); ok {
		b.bind(self)
	}
}

// PID returns the process that runs the struct, or the zero PID before it runs.
func (a Actor) PID() actorsys.PID { return a.self }

// OnInit does nothing at the actor's start.
// A method of this name on the struct that embeds Actor replaces it.
func (Actor) OnInit(livectx.Ctx) error { return nil }

// OnActorNameConflict ends the actor, which lost its name to another process.
// A method of this name on the struct that embeds Actor replaces it.
func (a Actor) OnActorNameConflict(lv livectx.Ctx, conflict bus.NameConflict) {
	if err := livectx.Kill(lv, a.self); err != nil {
		log.Printf("actor: %v lost the name %q to %v and stays: %v", a.self, conflict.Name, conflict.Winner, err)
	}
}

func (a *Actor) bind(self actorsys.PID) { a.self = self }

// NOTE: hasActor is unexported, so HasActor holds for no type outside this package without an embedded Actor.
func (Actor) hasActor() {}

// nameConflictMessage is no method name, so no handler and no proxy's call has it.
const nameConflictMessage = "name conflict"

// IsCallback reports whether bennu itself calls an actor's method of the name, so the method is no handler.
func IsCallback(method string) bool {
	m, ok := reflect.TypeFor[Actor]().MethodByName(method)
	// The receiver comes first, so a callback has its Ctx second.
	return ok && m.Type.NumIn() > 1 && m.Type.In(1) == reflect.TypeFor[livectx.Ctx]()
}
