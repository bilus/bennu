package bennu //nolint:revive // app.go holds the package comment

import (
	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/pkg/bus"
)

// Actor marks the struct that embeds it as an actor.
//
// A handler or an OnInit that calls its own actor gets no reply: the call fails after its time limit.
//
// Arguments and replies are not copied: treat a slice, a map or a pointer as
// read-only once it has crossed to another actor or view.
type Actor = actor.Actor

// PID identifies one running actor or view.
type PID = actorsys.PID

// ActorNameConflict tells an actor that another process took its name.
type ActorNameConflict = bus.NameConflict

// ErrNoProcess is the error of a call or cast to a PID that no process runs under.
var ErrNoProcess = actorsys.ErrNoProcess

// ErrBadCall is the error of a call whose method or arguments the process does not take.
// A process of another node returns it when that node runs another version of the program.
// A cast to another node only logs it there.
var ErrBadCall = bus.ErrBadCall

// Topic marks the interface that embeds it as a topic.
type Topic = actor.Topic

// refShape is the form of every generated Ref type: a struct with an actor's PID and its name.
type refShape interface {
	~struct {
		PID  PID
		Name string
	}
}

// Spawn starts an actor with factory's result as its state and returns its Ref after its OnInit.
//
// It returns the error returned by the factory function or by OnInit. An
// OnInit that calls the actor that spawns it gets no reply: the call fails
// after its time limit.
func Spawn[P interface {
	actor.CallbackWitness[T]
	Ref() R
}, R refShape, T actor.HasActor](lv Ctx, factory func() (P, error)) (R, error) {
	pid, err := actor.Spawn[T, P](lv, func() (*T, error) {
		a, err := factory()
		return (*T)(a), err
	})
	return R{PID: pid, Name: ""}, err //nolint:wrapcheck // the actor system names the spawn
}

// SpawnNamed starts an actor, registers it under the name, and returns its Ref after its OnInit.
//
// When an actor of the same type is registered under the name, SpawnNamed
// returns that actor's Ref with started false, and the factory does not run.
// The name is free again once the actor has ended. Each actor type has its
// own names.
//
// The Ref holds the name and the PID, and the name decides: a later call
// reaches whichever actor is then registered under it, also after a restart.
// R{PID: ref.PID} reaches this one actor alone. Without a registry shared by
// all nodes, the name in a Ref sent to another node means that node's actor.
//
// An actor that loses its name to another process gets OnActorNameConflict,
// which ends it unless the actor has its own method of that name.
func SpawnNamed[P interface {
	actor.CallbackWitness[T]
	Ref() R
}, R refShape, T actor.HasActor](lv Ctx, factory func() (P, error), name string) (ref R, started bool, err error) {
	pid, started, err := actor.SpawnNamed[T, P](lv, func() (*T, error) {
		a, err := factory()
		return (*T)(a), err
	}, name)
	if err != nil {
		return R{}, false, err //nolint:wrapcheck // the actor system names the spawn
	}
	return R{PID: pid, Name: name}, started, nil
}

// Whereis returns the Ref of the actor registered under the name, and false for a name free among R's actors.
// As with SpawnNamed, the Ref holds the name, which decides over its PID.
func Whereis[R interface {
	refShape
	RefersTo(*T)
}, T actor.HasActor](lv Ctx, name string) (R, bool, error) {
	pid, held, err := actor.Whereis[T](lv, name)
	if err != nil || !held {
		return R{}, false, err //nolint:wrapcheck // the actor system names the lookup
	}
	return R{PID: pid, Name: name}, true, nil
}

// Kill ends the actor after the handler that runs at that moment; its queued messages do not run.
//
// It cancels the lv of the actor's handlers, so a handler's I/O with lv as
// its context ends early; context.Cause(lv) is then ErrNoProcess.
// A caller that waits for the actor gets ErrNoProcess. Kill returns
// ErrNoProcess for a PID without a process, and an error for a view's PID.
func Kill(lv Ctx, pid PID) error {
	return livectx.Kill(lv, pid) //nolint:wrapcheck // the actor system names the kill
}
