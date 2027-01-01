package main

import (
	"fmt"
	"net/http"
	"strconv"
	"sync/atomic"

	"github.com/bilus/bennu"
)

// counters serves the counter pages.
//
// A count lasts as long as the program: no actor ends, and none is stored.
type counters struct {
	http.Handler //exhaustruct:optional

	app  bennu.App
	last atomic.Int64 //exhaustruct:optional the id of the newest counter
}

// counterView is the page state of /counters/{id}: the count as the actor last announced it.
type counterView struct {
	bennu.Actor //exhaustruct:optional

	N int //exhaustruct:optional

	id      string     //exhaustruct:optional set by OnMount
	counter CounterRef //exhaustruct:optional set by OnMount
}

// newCounters returns the handler of the counter pages.
func newCounters() (*counters, error) {
	app, err := bennu.NewApp()
	if err != nil {
		return nil, fmt.Errorf("counters: %w", err)
	}
	c := &counters{app: app}
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", http.RedirectHandler("/counters/new", http.StatusSeeOther))
	mux.HandleFunc("GET /counters/new", c.serveNew)
	mux.Handle(c.app.Handler("/counters/{id}", counterPageTree, counterViewFactory))
	mux.Handle(c.app.Assets())
	mux.Handle(c.app.Socket())
	c.Handler = mux
	return c, nil
}

// serveNew sends the browser to the page of an unused id; the page's view starts the counter.
func (c *counters) serveNew(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/counters/"+strconv.FormatInt(c.last.Add(1), 10), http.StatusSeeOther)
}

// counterViewFactory creates the view of a counter.
func counterViewFactory() (*counterView, error) { return &counterView{}, nil }

// OnMount finds the counter's actor by its name and starts it for the first view of the id.
// It subscribes before it reads the count, so no change between the two is lost.
func (v *counterView) OnMount(lv bennu.Ctx, p bennu.Params) error {
	v.id = p.PathValue("id")
	counter, _, err := bennu.SpawnNamed(lv, func() (*Counter, error) { return &Counter{id: v.id}, nil }, v.id)
	if err != nil {
		return fmt.Errorf("counter %s: %w", v.id, err)
	}
	v.counter = counter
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
