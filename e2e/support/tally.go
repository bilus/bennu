// Package main serves the pages of the Playwright tests.
package main

import (
	"sync"

	"github.com/bilus/bennu"
)

// Tally keeps one total for all pages of its key.
type Tally struct {
	bennu.Actor

	key   string // names the tally's topic
	total int
}

// tallies holds the one tally of each key, which the first page of the key spawns.
type tallies struct {
	mu   sync.Mutex
	refs map[string]TallyRef
}

// at returns the tally of key and spawns it at the first request.
func (ts *tallies) at(lv bennu.Ctx, key string) (TallyRef, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ref, ok := ts.refs[key]; ok {
		return ref, nil
	}
	pid, err := bennu.Spawn(lv, func() (*Tally, error) {
		return &Tally{key: key, total: 0}, nil //nolint:exhaustruct_v5 // the runtime fills the embedded Actor
	})
	if err != nil {
		return TallyRef{}, err //nolint:wrapcheck // Spawn names the actor
	}
	ts.refs[key] = TallyRef{PID: pid}
	return ts.refs[key], nil
}

// TallyEvents tells the pages of a tally about its changes.
type TallyEvents interface {
	bennu.Topic
	Added(lv bennu.Ctx, total int)
}

// Add adds n, tells every page of the tally and returns the new total.
func (t *Tally) Add(lv bennu.Ctx, n int) (int, error) {
	t.total += n
	_, err := TallyEventsTopic{Name: t.key}.Added(lv, t.total)
	return t.total, err
}

// Total returns the total.
func (t *Tally) Total(bennu.Ctx) (int, error) {
	return t.total, nil
}

// tallyPage is the page state of /tally/{key}: the total of that tally.
type tallyPage struct {
	bennu.Actor

	Total int

	key     string
	tallies *tallies
	tally   TallyRef // set by Init
}

// mount creates the page of the tally that the path names.
func (ts *tallies) mount(p bennu.Params) (*tallyPage, error) {
	return &tallyPage{Total: 0, key: p.PathValue("key"), tallies: ts, tally: TallyRef{PID: 0}}, nil //nolint:exhaustruct_v5 // the runtime fills the embedded Actor
}

// Init subscribes to the tally's events and then reads its total.
func (p *tallyPage) Init(lv bennu.Ctx) error {
	if err := (TallyEventsTopic{Name: p.key}).Subscribe(lv, p); err != nil {
		return err
	}
	tally, err := p.tallies.at(lv, p.key)
	if err != nil {
		return err
	}
	p.tally = tally
	p.Total, err = tally.Total(lv)
	return err
}

// Add is the handler of the button: it adds one to the page's tally.
// A handler has no error result, so a failed call ends the page with a panic.
func (p *tallyPage) Add(lv bennu.Ctx) {
	if _, err := p.tally.Add(lv, 1); err != nil {
		panic(err)
	}
}

// Added shows the total that the tally announced.
func (p *tallyPage) Added(_ bennu.Ctx, total int) {
	p.Total = total
}
