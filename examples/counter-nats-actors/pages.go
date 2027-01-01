package main

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/bilus/bennu"
)

// counterView is the page state of /counters/{id}: the count as the actor last announced it.
type counterView struct {
	bennu.Actor //exhaustruct:optional

	id             string //exhaustruct:optional set by OnMount
	replica        string // serves this page
	count          Count  //exhaustruct:optional
	lastCallFailed bool   //exhaustruct:optional
}

// newCounters returns the handler of the counter pages of one replica.
func newCounters(app bennu.App, replica string) http.Handler {
	factory := func() (*counterView, error) { return &counterView{replica: replica}, nil }
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", http.RedirectHandler("/counters/new", http.StatusSeeOther))
	mux.HandleFunc("GET /counters/new", serveNew)
	mux.Handle(app.Handler("/counters/{id}", counterPageTree, factory))
	mux.Handle(app.Assets())
	mux.Handle(app.Socket())
	return mux
}

// serveNew sends the browser to the page of a counter with a new id.
func serveNew(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/counters/"+strings.ToLower(rand.Text()[:8]), http.StatusSeeOther)
}

// findCounter returns the actor of the counter id, on whichever replica it runs.
// If none runs, this replica starts one that counts on from n.
func findCounter(lv bennu.Ctx, id, replica string, n int) (CounterRef, error) {
	counter, _, err := bennu.SpawnNamed(lv, func() (*Counter, error) {
		return &Counter{id: id, count: Count{N: n, Owner: replica}}, nil
	}, id)
	if err != nil {
		return CounterRef{}, fmt.Errorf("counter %s: %w", id, err)
	}
	return counter, nil
}

// OnMount subscribes before it reads the count, so no change between the two is lost.
func (v *counterView) OnMount(lv bennu.Ctx, p bennu.Params) error {
	v.id = p.PathValue("id")
	if err := (CounterEventsTopic{Name: v.id}).Subscribe(lv, v); err != nil {
		return err
	}
	counter, err := findCounter(lv, v.id, v.replica, 0)
	if err != nil {
		return err
	}
	v.count, err = counter.Get(lv)
	return err
}

// Inc is the handler of the plus button.
func (v *counterView) Inc(lv bennu.Ctx) {
	v.call(lv, func(counter CounterRef) (Count, error) { return counter.Add(lv, 1) })
}

// Dec is the handler of the minus button.
func (v *counterView) Dec(lv bennu.Ctx) {
	v.call(lv, func(counter CounterRef) (Count, error) { return counter.Add(lv, -1) })
}

// Reset is the handler of the reset button.
func (v *counterView) Reset(lv bennu.Ctx) {
	v.call(lv, func(counter CounterRef) (Count, error) { return counter.Reset(lv) })
}

// Changed shows the count that the actor announced.
func (v *counterView) Changed(_ bennu.Ctx, count Count) { v.count = count }

// Count is the count as text.
func (v *counterView) Count() string { return strconv.Itoa(v.count.N) }

// ID is the counter's id.
func (v *counterView) ID() string { return v.id }

// Replica names the replica that serves the page.
func (v *counterView) Replica() string { return v.replica }

// Owner names the replica that runs the counter.
func (v *counterView) Owner() string { return v.count.Owner }

// LastCallFailed reports whether the last click changed nothing.
func (v *counterView) LastCallFailed() bool { return v.lastCallFailed }

// call passes the counter's actor to change and shows the returned count.
// After a failure the page keeps its count and says so.
// It looks the actor up each time, since the replica of the last one can have ended.
func (v *counterView) call(lv bennu.Ctx, change func(CounterRef) (Count, error)) {
	counter, err := findCounter(lv, v.id, v.replica, v.count.N)
	var count Count
	if err == nil {
		count, err = change(counter)
	}
	v.lastCallFailed = err != nil
	if v.lastCallFailed {
		lv.Warn("change failed", "counter", v.id, "error", err.Error())
		return
	}
	v.count = count
}
