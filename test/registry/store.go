// Package registry lets tests share registered names between nodes without a server.
package registry

import (
	"cmp"
	"context"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/bilus/bennu/internal/mailbox"
	"github.com/bilus/bennu/internal/safe"
	"github.com/bilus/bennu/pkg/bus"
)

// Store is a bus.RegistryStore in memory, for the nodes of one test.
type Store struct {
	mu       sync.Mutex
	revision uint64
	// nodes holds the time at which each node's record expires.
	nodes    map[string]time.Time
	names    map[string]bus.Registration
	watchers map[*mailbox.Mailbox[change]]struct{}
	// delivery is locked while a watcher takes a change.
	delivery sync.Mutex
}

var _ bus.RegistryStore = (*Store)(nil)

// NewStore returns an empty store that keeps a node for 30 seconds.
func NewStore() *Store {
	return &Store{
		mu:       sync.Mutex{},
		revision: 0,
		nodes:    map[string]time.Time{},
		names:    map[string]bus.Registration{},
		watchers: map[*mailbox.Mailbox[change]]struct{}{},
		delivery: sync.Mutex{},
	}
}

// RenewNode implements bus.RegistryStore.
func (s *Store) RenewNode(ctx context.Context, node string) error {
	return s.update(ctx, func() {
		if _, known := s.nodes[node]; !known {
			s.publish(func(w bus.RegistryWatcher) { w.NodeAdded(node) })
		}
		s.nodes[node] = time.Now().Add(nodeTTL)
		time.AfterFunc(nodeTTL, func() { s.expireNode(node) })
	})
}

// RemoveNode implements bus.RegistryStore.
func (s *Store) RemoveNode(ctx context.Context, node string) error {
	return s.update(ctx, func() { s.removeNode(node) })
}

// HasNode implements bus.RegistryStore.
func (s *Store) HasNode(ctx context.Context, node string) (known bool, err error) {
	err = s.update(ctx, func() { _, known = s.nodes[node] })
	return known, err
}

// NodeTTL implements bus.RegistryStore.
func (s *Store) NodeTTL() time.Duration { return nodeTTL }

// AddProcess implements bus.RegistryStore.
func (s *Store) AddProcess(ctx context.Context, name string, process bus.PID) (r bus.Registration, added bool, err error) {
	err = s.update(ctx, func() {
		present, taken := s.names[name]
		if taken {
			r = present
			return
		}
		r, added = s.register(name, process), true
	})
	return r, added, err
}

// ReplaceProcess implements bus.RegistryStore.
func (s *Store) ReplaceProcess(ctx context.Context, old bus.Registration, process bus.PID) (r bus.Registration, replaced bool, err error) {
	err = s.update(ctx, func() {
		if s.isPresent(old) {
			r, replaced = s.register(old.Name, process), true
		}
	})
	return r, replaced, err
}

// RemoveProcess implements bus.RegistryStore.
func (s *Store) RemoveProcess(ctx context.Context, r bus.Registration) error {
	return s.update(ctx, func() {
		if !s.isPresent(r) {
			return
		}
		delete(s.names, r.Name)
		s.revision++
		revision := s.revision
		s.publish(func(w bus.RegistryWatcher) { w.ProcessRemoved(r.Name, revision) })
	})
}

// Watch implements bus.RegistryStore.
func (s *Store) Watch(w bus.RegistryWatcher) (stop func(), err error) {
	s.mu.Lock()
	var nodes []string
	for node := range s.nodes {
		nodes = append(nodes, node)
	}
	var registrations []bus.Registration
	for _, r := range s.names {
		registrations = append(registrations, r)
	}
	changes := mailbox.New[change]()
	s.watchers[changes] = struct{}{}
	s.mu.Unlock()
	for _, node := range nodes {
		w.NodeAdded(node)
	}
	slices.SortFunc(registrations, func(x, y bus.Registration) int { return cmp.Compare(x.Revision, y.Revision) })
	for _, r := range registrations {
		w.ProcessAdded(r)
	}
	safe.Go(func() error {
		for {
			deliver, open := changes.Take(nil)
			if !open {
				return nil
			}
			err := safe.Run(func() error {
				s.delivery.Lock()
				defer s.delivery.Unlock()
				deliver(w)
				return nil
			})
			if err != nil {
				log.Printf("registry: a watcher panicked: %v", err)
			}
		}
	})
	return func() {
		s.mu.Lock()
		delete(s.watchers, changes)
		s.mu.Unlock()
		changes.Close()
	}, nil
}

// PauseWatchers keeps later changes from the watchers until resume, as a slow network does.
func (s *Store) PauseWatchers() (resume func()) {
	s.delivery.Lock()
	return s.delivery.Unlock
}

// IsEmpty reports whether the store has neither a node nor a name.
func (s *Store) IsEmpty() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.nodes) == 0 && len(s.names) == 0
}

const nodeTTL = 30 * time.Second

// change passes one change of the store to a watcher.
type change func(w bus.RegistryWatcher)

// update runs one operation under mu, unless ctx has ended.
func (s *Store) update(ctx context.Context, operation func()) error {
	if err := ctx.Err(); err != nil {
		return err //nolint:wrapcheck // a store without a server has nothing to add
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	operation()
	return nil
}

// expireNode removes the node unless a later RenewNode has extended its record.
func (s *Store) expireNode(node string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !time.Now().Before(s.nodes[node]) {
		s.removeNode(node)
	}
}

// removeNode removes a known node; the caller holds mu.
func (s *Store) removeNode(node string) {
	if _, known := s.nodes[node]; known {
		delete(s.nodes, node)
		s.publish(func(w bus.RegistryWatcher) { w.NodeRemoved(node) })
	}
}

// register writes a registration with a new revision; the caller holds mu.
func (s *Store) register(name string, process bus.PID) bus.Registration {
	s.revision++
	r := bus.Registration{Name: name, Process: process, Revision: s.revision}
	s.names[name] = r
	s.publish(func(w bus.RegistryWatcher) { w.ProcessAdded(r) })
	return r
}

// isPresent reports whether no change of the name has followed r; the caller holds mu.
func (s *Store) isPresent(r bus.Registration) bool {
	present, taken := s.names[r.Name]
	return taken && present.Revision == r.Revision
}

// publish queues the change for each watcher; the caller holds mu.
func (s *Store) publish(c change) {
	for changes := range s.watchers {
		changes.Put(c)
	}
}
