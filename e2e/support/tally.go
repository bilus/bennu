// Package main serves the pages of the Playwright tests.
package main

import (
	"fmt"
	"sync"

	"github.com/bilus/bennu"
	testactor "github.com/bilus/bennu/internal/test/actor"
)

// Echo is an actor that calls back the one view that pings it.
type Echo struct {
	bennu.Actor
}

// Ping tells the view that the ping arrived.
// NOTE: the view waits for Ping in its own handler, so a call of Pinged would wait for the view in turn.
func (e *Echo) Ping(lv bennu.Ctx, view bennu.PID) error {
	return tallyPageRef{PID: view, Name: ""}.CastPinged(lv)
}

// tallies holds the one tally of each key, which the first page of the key spawns.
type tallies struct {
	mu   sync.Mutex
	refs map[string]testactor.TallyRef
	echo EchoRef
}

// at returns the tally of key and spawns it at the first request.
func (ts *tallies) at(lv bennu.Ctx, key string) (testactor.TallyRef, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ref, ok := ts.refs[key]; ok {
		return ref, nil
	}
	ref, err := bennu.Spawn(lv, func() (*testactor.Tally, error) {
		return testactor.NewTally(key, nil), nil // no page calls Pause, so the tally needs no gate
	})
	if err != nil {
		return testactor.TallyRef{}, err //nolint:wrapcheck // Spawn names the actor
	}
	ts.refs[key] = ref
	return ref, nil
}

// tallyPage is the page state of /tally/{key}: the total of that tally.
type tallyPage struct {
	bennu.Actor

	Total   int
	Reached string // "yes" once the echo called this view back

	key     string // set by OnMount
	tallies *tallies
	tally   testactor.TallyRef // set by OnMount
}

// factory creates the view of one of the tallies.
func (ts *tallies) factory() (*tallyPage, error) {
	return &tallyPage{Total: 0, Reached: "no", key: "", tallies: ts, tally: testactor.TallyRef{PID: bennu.PID{}, Name: ""}}, nil //nolint:exhaustruct_v5 // the runtime fills the embedded Actor
}

// OnMount subscribes to the events of the tally that the path names and then reads its total.
func (p *tallyPage) OnMount(lv bennu.Ctx, params bennu.Params) error {
	p.key = params.PathValue("key")
	if err := (testactor.TallyEventsTopic{Name: p.key}).Subscribe(lv, p); err != nil {
		return fmt.Errorf("subscribe to the tally %s: %w", p.key, err)
	}
	tally, err := p.tallies.at(lv, p.key)
	if err != nil {
		return err
	}
	p.tally = tally
	if p.Total, err = tally.Total(lv); err != nil {
		return fmt.Errorf("read the tally %s: %w", p.key, err)
	}
	return nil
}

// Add is the handler of the button: it adds one to the page's tally, which then tells every page.
// A handler has no error result, so a failed call ends the page with a panic.
func (p *tallyPage) Add(lv bennu.Ctx) {
	if _, err := p.tally.Add(lv, 1); err != nil {
		panic(err)
	}
	if _, err := p.tally.Announce(lv); err != nil {
		panic(err)
	}
}

// Ping is the handler of the ping button: it gives the echo this view's PID.
func (p *tallyPage) Ping(lv bennu.Ctx) {
	if err := p.tallies.echo.Ping(lv, p.PID()); err != nil {
		panic(err)
	}
}

// Pinged records the echo's call to this view.
func (p *tallyPage) Pinged(bennu.Ctx) {
	p.Reached = "yes"
}

// Added shows the total that the tally announced.
func (p *tallyPage) Added(_ bennu.Ctx, total int) {
	p.Total = total
}
