package registry

import (
	"context"
	"errors"
	"sync"

	"github.com/bilus/bennu/pkg/bus"
)

// ErrCutOff is the error of a BadNetworkStore that is cut off.
var ErrCutOff = errors.New("the store does not answer")

// BadNetworkStore lets a test cut one node off from the Store that it shares with the others.
type BadNetworkStore struct {
	*Store

	mu     sync.Mutex
	cutOff bool
	// missedChanges holds the changes that the node's watcher gets after Reconnect.
	missedChanges []func()
}

var _ bus.RegistryStore = (*BadNetworkStore)(nil)

// NewBadNetworkStore returns one node's way to the store, which works until CutOff.
func NewBadNetworkStore(s *Store) *BadNetworkStore {
	return &BadNetworkStore{Store: s, mu: sync.Mutex{}, cutOff: false, missedChanges: nil}
}

// CutOff makes each operation fail and holds back the changes, until Reconnect.
func (s *BadNetworkStore) CutOff() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cutOff = true
}

// Reconnect ends a CutOff and passes on the changes since then.
func (s *BadNetworkStore) Reconnect() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, change := range s.missedChanges {
		change()
	}
	s.cutOff, s.missedChanges = false, nil
}

// RenewNode implements bus.RegistryStore.
func (s *BadNetworkStore) RenewNode(ctx context.Context, node string) error {
	if err := s.answer(); err != nil {
		return err
	}
	return s.Store.RenewNode(ctx, node)
}

// RemoveNode implements bus.RegistryStore.
func (s *BadNetworkStore) RemoveNode(ctx context.Context, node string) error {
	if err := s.answer(); err != nil {
		return err
	}
	return s.Store.RemoveNode(ctx, node)
}

// HasNode implements bus.RegistryStore.
func (s *BadNetworkStore) HasNode(ctx context.Context, node string) (bool, error) {
	if err := s.answer(); err != nil {
		return false, err
	}
	return s.Store.HasNode(ctx, node)
}

// AddProcess implements bus.RegistryStore.
func (s *BadNetworkStore) AddProcess(ctx context.Context, name string, process bus.PID) (bus.Registration, bool, error) {
	if err := s.answer(); err != nil {
		return bus.Registration{}, false, err
	}
	return s.Store.AddProcess(ctx, name, process)
}

// ReplaceProcess implements bus.RegistryStore.
func (s *BadNetworkStore) ReplaceProcess(ctx context.Context, old bus.Registration, process bus.PID) (bus.Registration, bool, error) {
	if err := s.answer(); err != nil {
		return bus.Registration{}, false, err
	}
	return s.Store.ReplaceProcess(ctx, old, process)
}

// RemoveProcess implements bus.RegistryStore.
func (s *BadNetworkStore) RemoveProcess(ctx context.Context, r bus.Registration) error {
	if err := s.answer(); err != nil {
		return err
	}
	return s.Store.RemoveProcess(ctx, r)
}

// Watch implements bus.RegistryStore.
func (s *BadNetworkStore) Watch(w bus.RegistryWatcher) (stop func(), err error) {
	return s.Store.Watch(delayedWatcher{store: s, watcher: w})
}

func (s *BadNetworkStore) answer() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cutOff {
		return ErrCutOff
	}
	return nil
}

// deliver passes the change on, or keeps it until Reconnect.
func (s *BadNetworkStore) deliver(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cutOff {
		s.missedChanges = append(s.missedChanges, change)
		return
	}
	change()
}

// delayedWatcher passes changes to the watcher while its store is not cut off.
type delayedWatcher struct {
	store   *BadNetworkStore
	watcher bus.RegistryWatcher
}

func (w delayedWatcher) NodeAdded(node string) {
	w.store.deliver(func() { w.watcher.NodeAdded(node) })
}

func (w delayedWatcher) NodeRemoved(node string) {
	w.store.deliver(func() { w.watcher.NodeRemoved(node) })
}

func (w delayedWatcher) ProcessAdded(r bus.Registration) {
	w.store.deliver(func() { w.watcher.ProcessAdded(r) })
}

func (w delayedWatcher) ProcessRemoved(name string, revision uint64) {
	w.store.deliver(func() { w.watcher.ProcessRemoved(name, revision) })
}
