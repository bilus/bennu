// Package mailbox queues the messages of one process.
package mailbox

import "sync"

// Mailbox lets a process take its messages in turn while no sender waits for it.
type Mailbox[T any] struct {
	mu     sync.Mutex
	queued []T // the waiting messages from head on; the places before it are free
	head   int
	closed bool
	// notEmpty holds a value while a message may wait, and closes with the mailbox.
	notEmpty chan struct{}
}

// New returns an empty mailbox without a limit.
func New[T any]() *Mailbox[T] {
	return &Mailbox[T]{mu: sync.Mutex{}, queued: nil, head: 0, closed: false, notEmpty: make(chan struct{}, 1)}
}

// Put queues m, or returns false once the mailbox is closed.
func (b *Mailbox[T]) Put(m T) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return false
	}
	b.queued = append(b.queued, m)
	b.signal()
	return true
}

// Take waits for the oldest message and removes it.
// It returns false once done or the mailbox is closed, also when messages wait.
func (b *Mailbox[T]) Take(done <-chan struct{}) (T, bool) {
	for {
		select {
		case <-done:
			var none T
			return none, false
		default:
		}
		if m, ok := b.tryTake(); ok {
			return m, true
		}
		select {
		case <-done:
		case _, open := <-b.notEmpty:
			if !open {
				var none T
				return none, false
			}
		}
	}
}

// Close drops the waiting messages; closing twice is harmless.
func (b *Mailbox[T]) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	b.queued, b.head = nil, 0
	close(b.notEmpty)
}

// compactThreshold is the number of read places before a mailbox moves its queue to smaller memory.
const compactThreshold = 1024

// tryTake removes the oldest message, and returns false for an empty mailbox.
func (b *Mailbox[T]) tryTake() (T, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var none T
	if b.head == len(b.queued) {
		return none, false
	}
	m := b.queued[b.head]
	b.queued[b.head] = none
	b.head++
	b.compact()
	if len(b.queued) > 0 {
		b.signal() // two Puts can leave one signal for two readers
	}
	return m, true
}

// compact reuses or frees the places before head; the caller holds mu.
func (b *Mailbox[T]) compact() {
	waiting := b.queued[b.head:]
	switch {
	case len(waiting) == 0:
		b.queued, b.head = b.queued[:0], 0
	case b.head >= compactThreshold && b.head >= len(waiting):
		// Each move of n messages follows n reads at least.
		b.queued, b.head = append(make([]T, 0, 2*len(waiting)), waiting...), 0
	}
}

// signal wakes a reader; the caller holds mu, and the mailbox is open.
func (b *Mailbox[T]) signal() {
	select {
	case b.notEmpty <- struct{}{}:
	default:
	}
}
