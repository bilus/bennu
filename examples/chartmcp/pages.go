package main

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/bilus/bennu"
)

// pages serves the live chart pages and spawns one chart actor per shown chart.
type pages struct {
	http.Handler

	app  bennu.App
	next atomic.Int64 // the number of chart ids handed out

	mu     sync.Mutex
	charts map[string]ChartActorRef // the actor of each shown chart, by the chart's id
}

// chartView is the page state of /charts/{id}: the chart as its actor last announced it.
type chartView struct {
	bennu.Actor

	Chart Chart

	pages *pages
	id    string        // set by OnMount
	actor ChartActorRef // set by OnMount
}

// newPages returns the handler of the live chart pages, with no charts.
func newPages() (*pages, error) {
	app, err := bennu.NewApp()
	if err != nil {
		return nil, fmt.Errorf("chartmcp: %w", err)
	}
	p := &pages{app: app, charts: map[string]ChartActorRef{}}
	mux := http.NewServeMux()
	mux.Handle(p.app.Handler("/charts/{id}", chartPageTree, p.factory))
	mux.Handle(p.app.Assets())
	mux.Handle(p.app.Socket())
	p.Handler = admitSandbox(mux)
	return p, nil
}

// show spawns the actor of c under a new id and returns the id.
func (p *pages) show(ctx context.Context, c Chart) (string, error) {
	id := "c" + strconv.FormatInt(p.next.Add(1), 10)
	chart, err := bennu.Spawn(p.app.Ctx(ctx), func() (*ChartActor, error) { return newChartActor(id, c), nil })
	if err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.charts[id] = chart
	return id, nil
}

// chart returns the actor of a shown chart; an unknown id is an error.
func (p *pages) chart(id string) (ChartActorRef, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ref, ok := p.charts[id]
	if !ok {
		return ChartActorRef{}, fmt.Errorf("no chart %q", id)
	}
	return ref, nil
}

// factory creates the view of a shown chart.
func (p *pages) factory() (*chartView, error) { return &chartView{pages: p}, nil }

// OnMount finds the chart that the path names; an unknown id is an error.
// It subscribes before it reads the chart, so no change between the two is lost.
func (v *chartView) OnMount(lv bennu.Ctx, p bennu.Params) error {
	v.id = p.PathValue("id")
	ref, err := v.pages.chart(v.id)
	if err != nil {
		return err
	}
	v.actor = ref
	if err := (ChartEventsTopic{Name: v.id}).Subscribe(lv, v); err != nil {
		return err
	}
	c, err := v.actor.Get(lv)
	v.Chart = c
	return err
}

// More is the handler of the button: it asks the chart's actor for another bar.
func (v *chartView) More(lv bennu.Ctx) {
	if _, err := v.actor.AddBar(lv, len(v.Chart.Values)%7+1); err != nil {
		lv.Warn("add bar failed", "error", err.Error())
	}
}

// Changed shows the chart that the actor announced.
func (v *chartView) Changed(_ bennu.Ctx, c Chart) {
	v.Chart = c
}

// Count is the number of bars as text.
func (v *chartView) Count() string { return strconv.Itoa(len(v.Chart.Values)) }

// SVG draws the chart.
func (v *chartView) SVG() string { return barsSVG(v.Chart.Title, v.Chart.Values) }
