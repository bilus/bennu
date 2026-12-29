package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/bilus/bennu"
)

// counters serves the counter pages of one replica and keeps its actor of each counter.
type counters struct {
	http.Handler //exhaustruct:optional

	app bennu.App

	mu   sync.Mutex            //exhaustruct:optional
	refs map[string]CounterRef // this replica's actor of each counter, by the counter's id
}

// counterView is the page state of /counters/{id}: the count as a replica last announced it.
type counterView struct {
	bennu.Actor //exhaustruct:optional

	count Count //exhaustruct:optional

	id      string
	counter CounterRef
}

// newCounters returns the handler of the counter pages of app.
func newCounters(app bennu.App) *counters {
	c := &counters{app: app, refs: map[string]CounterRef{}}
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", http.RedirectHandler("/counters/new", http.StatusSeeOther))
	mux.HandleFunc("GET /counters/new", serveNew)
	mux.Handle(c.app.Handler("/counters/{id}", counterPageTree, c.mount))
	mux.Handle(c.app.Assets())
	mux.Handle(c.app.Socket())
	c.Handler = mux
	return c
}

// counter returns this replica's actor of the counter and starts it on first use.
func (c *counters) counter(id string) (CounterRef, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ref, ok := c.refs[id]; ok {
		return ref, nil
	}
	pid, err := bennu.Spawn(c.app.Ctx(context.Background()), func() (*Counter, error) { return &Counter{id: id}, nil })
	if err != nil {
		return CounterRef{}, fmt.Errorf("counter %s: %w", id, err)
	}
	c.refs[id] = CounterRef{PID: pid}
	return c.refs[id], nil
}

// mount creates the view of a counter. Every id names a counter, so a replica can open one that another started.
func (c *counters) mount(params bennu.Params) (*counterView, error) {
	id := params.PathValue("id")
	ref, err := c.counter(id)
	if err != nil {
		return nil, err
	}
	return &counterView{id: id, counter: ref}, nil
}

// serveNew sends the browser to the page of a counter with a new id.
func serveNew(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/counters/"+strings.ToLower(rand.Text()[:8]), http.StatusSeeOther)
}

// Init subscribes before it reads the count, so no change between the two is lost.
func (v *counterView) Init(lv bennu.Ctx) error {
	if err := (CounterEventsTopic{Name: v.id}).Subscribe(lv, v); err != nil {
		return err
	}
	count, err := v.counter.Get(lv)
	v.Changed(lv, count)
	return err
}

// Inc is the handler of the plus button.
func (v *counterView) Inc(lv bennu.Ctx) {
	v.warn(lv, "add", func() (Count, error) { return v.counter.Add(lv, 1) })
}

// Dec is the handler of the minus button.
func (v *counterView) Dec(lv bennu.Ctx) {
	v.warn(lv, "add", func() (Count, error) { return v.counter.Add(lv, -1) })
}

// Reset is the handler of the reset button.
func (v *counterView) Reset(lv bennu.Ctx) {
	v.warn(lv, "reset", func() (Count, error) { return v.counter.Reset(lv) })
}

// Changed shows the count that a replica announced, unless the page holds a newer one.
func (v *counterView) Changed(_ bennu.Ctx, count Count) {
	if count.Version >= v.count.Version {
		v.count = count
	}
}

// Count is the count as text.
func (v *counterView) Count() string { return strconv.Itoa(v.count.N) }

// ID is the counter's id.
func (v *counterView) ID() string { return v.id }

// warn reports a failed call to the counter; the count on the page stays as it is.
func (v *counterView) warn(lv bennu.Ctx, what string, call func() (Count, error)) {
	if _, err := call(); err != nil {
		lv.Warn(what+" failed", "counter", v.id, "error", err.Error())
	}
}
