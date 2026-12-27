// Package actortest holds an actor and a topic for the tests of the generated proxies.
package actortest

import (
	"errors"
	"sync/atomic"

	"github.com/bilus/bennu"
)

// ErrBroken is the factory's error for the key "broken".
var ErrBroken = errors.New("actortest: broken tally")

// Tally keeps one total per key.
type Tally struct {
	bennu.Actor

	total int
	gate  <-chan struct{}
}

// NewTallyFactory returns a factory that counts its calls and fails for the key "broken".
func NewTallyFactory(starts *atomic.Int32, gate <-chan struct{}) func(bennu.Ctx, string) (*Tally, error) {
	return func(_ bennu.Ctx, key string) (*Tally, error) {
		starts.Add(1)
		if key == "broken" {
			return nil, ErrBroken
		}
		return &Tally{total: 0, gate: gate}, nil //nolint:exhaustruct_v5 // the runtime fills the embedded Actor
	}
}

// Add adds n and returns the new total.
func (t *Tally) Add(_ bennu.Ctx, n int) (int, error) {
	t.total += n
	return t.total, nil
}

// Total returns the total.
func (t *Tally) Total(bennu.Ctx) (int, error) { return t.total, nil }

// Reset sets the total to zero.
func (t *Tally) Reset(bennu.Ctx) { t.total = 0 }

// Pause holds the tally until the gate closes.
func (t *Tally) Pause(bennu.Ctx) { <-t.gate }
