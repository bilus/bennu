package bus

import (
	"context"
	"time"
)

// RegistryStore keeps the nodes and the named processes of a network registry.
//
// It makes no decision: NetworkRegistry decides who gets a name.
type RegistryStore interface {
	// RenewNode records that the node runs, until NodeTTL has passed without another call.
	RenewNode(ctx context.Context, node string) error
	// RemoveNode removes the record of the node at once.
	RemoveNode(ctx context.Context, node string) error
	// HasNode reports whether the store has a record of the node.
	HasNode(ctx context.Context, node string) (bool, error)
	// NodeTTL returns how long the record of a node lasts.
	NodeTTL() time.Duration

	// AddProcess registers the process under a free name. A name is unique among all nodes.
	// For a taken name it returns the present registration and false.
	AddProcess(ctx context.Context, name string, process PID) (r Registration, added bool, err error)
	// ReplaceProcess is a compare-and-swap: it registers the process in place of old,
	// and returns false when old is no longer the present registration.
	ReplaceProcess(ctx context.Context, old Registration, process PID) (r Registration, replaced bool, err error)
	// RemoveProcess removes the registration, and changes nothing when another one has replaced it.
	RemoveProcess(ctx context.Context, r Registration) error

	// Watch passes w the present nodes and registrations, then returns, and passes each later change until stop.
	// The calls about processes run in turn, in the order of their revisions.
	Watch(w RegistryWatcher) (stop func(), err error)
}

// Registration says which process has a name.
type Registration struct {
	Name    string
	Process PID
	// Revision grows with each change of the store's names, also of another name.
	Revision uint64
}

// RegistryWatcher takes the changes of a RegistryStore.
type RegistryWatcher interface {
	NodeAdded(node string)
	// NodeRemoved tells of a node that left or whose record expired.
	NodeRemoved(node string)
	ProcessAdded(r Registration)
	ProcessRemoved(name string, revision uint64)
}
