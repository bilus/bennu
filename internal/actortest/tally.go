// Package actortest holds actors and a topic for the tests of the generated proxies.
package actortest

import "github.com/bilus/bennu"

// Tally keeps one total and announces it under its name.
type Tally struct {
	bennu.Actor

	name  string
	total int
	gate  <-chan struct{}
}

// NewTally creates a tally that announces under name and that Pause holds until gate closes.
func NewTally(name string, gate <-chan struct{}) *Tally {
	return &Tally{name: name, total: 0, gate: gate} //nolint:exhaustruct_v5 // the runtime fills the embedded Actor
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
