package main

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"

	"github.com/bilus/bennu"
)

// counters serves the counter pages and keeps the actor of each counter.
//
// A count lasts as long as the program: no actor ends, and none is stored.
type counters struct {
	http.Handler //exhaustruct:optional

	app bennu.App

	mu   sync.Mutex            //exhaustruct:optional
	refs map[string]CounterRef // the actor of each counter, by the counter's id
}

// counterView is the page state of /counters/{id}: the count as the actor last announced it.
type counterView struct {
	bennu.Actor //exhaustruct:optional

	N int //exhaustruct:optional

	id      string
	counter CounterRef
}

// newCounters returns the handler of the counter pages, with no counters.
func newCounters() (*counters, error) {
	app, err := bennu.NewApp()
	if err != nil {
		return nil, fmt.Errorf("counters: %w", err)
	}
	c := &counters{app: app, refs: map[string]CounterRef{}}
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", http.RedirectHandler("/counters/new", http.StatusSeeOther))
	mux.HandleFunc("GET /counters/new", c.serveNew)
	mux.Handle(c.app.Handler("/counters/{id}", counterPageTree, c.mount))
	mux.Handle(c.app.Assets())
	mux.Handle(c.app.Socket())
	c.Handler = mux
	return c, nil
}

// create spawns the actor of a new counter and returns the counter's id.
func (c *counters) create(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := strconv.Itoa(len(c.refs) + 1)
	pid, err := bennu.Spawn(c.app.Ctx(ctx), func() (*Counter, error) { return &Counter{id: id}, nil })
	if err != nil {
		return "", fmt.Errorf("counter %s: %w", id, err)
	}
	c.refs[id] = CounterRef{PID: pid}
	return id, nil
}

// serveNew creates a counter and sends the browser to its page.
func (c *counters) serveNew(w http.ResponseWriter, r *http.Request) {
	id, err := c.create(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/counters/"+id, http.StatusSeeOther)
}

// mount creates the view of a counter; an unknown id is an error.
func (c *counters) mount(params bennu.Params) (*counterView, error) {
	id := params.PathValue("id")
	c.mu.Lock()
	defer c.mu.Unlock()
	ref, ok := c.refs[id]
	if !ok {
		return nil, fmt.Errorf("no counter %q", id)
	}
	return &counterView{id: id, counter: ref}, nil
}

// Init subscribes before it reads the count, so no change between the two is lost.
func (v *counterView) Init(lv bennu.Ctx) error {
	if err := (CounterEventsTopic{Name: v.id}).Subscribe(lv, v); err != nil {
		return err
	}
	n, err := v.counter.Get(lv)
	v.N = n
	return err
}

// Inc is the handler of the plus button.
func (v *counterView) Inc(lv bennu.Ctx) {
	v.warn(lv, "add", func() (int, error) { return v.counter.Add(lv, 1) })
}

// Dec is the handler of the minus button.
func (v *counterView) Dec(lv bennu.Ctx) {
	v.warn(lv, "add", func() (int, error) { return v.counter.Add(lv, -1) })
}

// Reset is the handler of the reset button.
func (v *counterView) Reset(lv bennu.Ctx) {
	v.warn(lv, "reset", func() (int, error) { return v.counter.Reset(lv) })
}

// Changed shows the count that the actor announced.
func (v *counterView) Changed(_ bennu.Ctx, n int) { v.N = n }

// Count is the count as text.
func (v *counterView) Count() string { return strconv.Itoa(v.N) }

// ID is the counter's id.
func (v *counterView) ID() string { return v.id }

// warn reports a failed call to the counter; the count on the page stays as it is.
func (v *counterView) warn(lv bennu.Ctx, what string, call func() (int, error)) {
	if _, err := call(); err != nil {
		lv.Warn(what+" failed", "counter", v.id, "error", err.Error())
	}
}
