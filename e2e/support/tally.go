// Package main serves the pages of the Playwright tests.
package main

import "github.com/bilus/bennu"

// Tally keeps one total for all pages of its key.
type Tally struct {
	bennu.Actor

	total int
}

// TallyEvents tells the pages of a tally about its changes.
type TallyEvents interface {
	bennu.Topic
	Added(lv bennu.Ctx, total int)
}

// Add adds n, tells every page of the tally and returns the new total.
func (t *Tally) Add(lv bennu.Ctx, n int) (int, error) {
	t.total += n
	_, err := TallyEventsTopic{Name: t.Key()}.Added(lv, t.total)
	return t.total, err
}

// Total returns the total.
func (t *Tally) Total(bennu.Ctx) (int, error) {
	return t.total, nil
}

func newTally(bennu.Ctx, string) (*Tally, error) {
	return &Tally{total: 0}, nil //nolint:exhaustruct_v5 // the runtime fills the embedded Actor
}

// tallyPage is the page state of /tally/{key}: the total of that tally.
type tallyPage struct {
	bennu.Actor

	Total int

	key string
}

func mountTally(p bennu.Params) (*tallyPage, error) {
	return &tallyPage{Total: 0, key: p.PathValue("key")}, nil //nolint:exhaustruct_v5 // the runtime fills the embedded Actor
}

// Init subscribes to the tally's events and then reads its total.
func (p *tallyPage) Init(lv bennu.Ctx) error {
	if err := (TallyEventsTopic{Name: p.key}).Subscribe(lv, p); err != nil {
		return err
	}
	total, err := TallyRef{Key: p.key}.Total(lv)
	p.Total = total
	return err
}

// Add is the handler of the button: it adds one to the page's tally.
// A handler has no error result, so a failed call ends the page with a panic.
func (p *tallyPage) Add(lv bennu.Ctx) {
	if _, err := (TallyRef{Key: p.key}).Add(lv, 1); err != nil {
		panic(err)
	}
}

// Added shows the total that the tally announced.
func (p *tallyPage) Added(_ bennu.Ctx, total int) {
	p.Total = total
}
