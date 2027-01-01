package bus

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Registry allows you to give a process a name. It works across all nodes of a cluster.
type Registry interface {
	// Join announces the node and passes onConflict the conflict for each name that one of the node's processes lost.
	// Leave frees the names of the node's processes; onConflict must not call it.
	Join(node string, onConflict func(NameConflict)) (leave func(), err error)
	// Register names a pid, unless a process is already registered under it. If so, it returns its PID.
	Register(ctx context.Context, name string, pid PID) (holder PID, err error)
	// Whereis returns the process registered under the name, and false for a free name.
	Whereis(ctx context.Context, name string) (holder PID, held bool, err error)
	// Unregister frees the name if pid is registered under it.
	Unregister(name string, pid PID) error
}

// NameConflict tells a node that its process lost a name to another process.
type NameConflict struct {
	Name   string
	Loser  PID
	Winner PID
}

// LocalRegistry returns a registry for the names of one process of an application.
// It reports no conflict, since no other process can register a name.
func LocalRegistry() Registry {
	return &localRegistry{names: map[string]PID{}}
}

var (
	errNoName  = errors.New("the name is empty")
	errNoOwner = errors.New("the PID names no process")
)

// localRegistry keeps the names in the memory of the process.
type localRegistry struct {
	mu    sync.Mutex //exhaustruct:optional
	names map[string]PID
}

func (r *localRegistry) Join(node string, _ func(NameConflict)) (func(), error) {
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		for name, holder := range r.names {
			if holder.Node == node {
				delete(r.names, name)
			}
		}
	}, nil
}

func (r *localRegistry) Register(_ context.Context, name string, pid PID) (PID, error) {
	switch {
	case name == "":
		return PID{}, fmt.Errorf("bus: register %v: %w", pid, errNoName)
	case pid.IsZero():
		return PID{}, fmt.Errorf("bus: register %s: %w", name, errNoOwner)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if holder, held := r.names[name]; held {
		return holder, nil
	}
	r.names[name] = pid
	return pid, nil
}

func (r *localRegistry) Whereis(_ context.Context, name string) (PID, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	holder, held := r.names[name]
	return holder, held, nil
}

func (r *localRegistry) Unregister(name string, pid PID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.names[name] == pid {
		delete(r.names, name)
	}
	return nil
}
