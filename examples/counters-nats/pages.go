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

	counters *counters
	id       string     //exhaustruct:optional set by OnMount
	counter  CounterRef //exhaustruct:optional set by OnMount
}

// newCounters returns the handler of the counter pages of app.
func newCounters(app bennu.App) *counters {
	c := &counters{app: app, refs: map[string]CounterRef{}}
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", http.RedirectHandler("/counters/new", http.StatusSeeOther))
	mux.HandleFunc("GET /counters/new", serveNew)
	mux.Handle(c.app.Handler("/counters/{id}", counterPageTree, c.factory))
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
	ref, err := bennu.Spawn(c.app.Ctx(context.Background()), func() (*Counter, error) { return &Counter{id: id}, nil })
	if err != nil {
		return CounterRef{}, fmt.Errorf("counter %s: %w", id, err)
	}
	c.refs[id] = ref
	return ref, nil
}

// factory creates the view of a counter.
func (c *counters) factory() (*counterView, error) { return &counterView{counters: c}, nil }

// serveNew sends the browser to the page of a counter with a new id.
func serveNew(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/counters/"+strings.ToLower(rand.Text()[:8]), http.StatusSeeOther)
}

// OnMount finds the counter that the path names. Every id names a counter, so a replica can open one that another started.
// It subscribes before it reads the count, so no change between the two is lost.
func (v *counterView) OnMount(lv bennu.Ctx, p bennu.Params) error {
	v.id = p.PathValue("id")
	ref, err := v.counters.counter(v.id)
	if err != nil {
		return err
	}
	v.counter = ref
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
