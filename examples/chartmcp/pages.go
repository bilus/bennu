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

// pages serves the live chart pages; the chart actors of its app hold the charts.
type pages struct {
	http.Handler

	app  bennu.App
	next atomic.Int64 // the number of chart ids handed out

	mu  sync.Mutex
	ids map[string]bool // the ids of the shown charts
}

// chartView is the page state of /charts/{id}: the chart as its actor last announced it.
type chartView struct {
	bennu.Actor

	Chart Chart

	id string
}

// newPages returns the handler of the live chart pages, with no charts.
func newPages() *pages {
	p := &pages{app: bennu.NewApp(), ids: map[string]bool{}}
	bennu.RegisterActor(&p.app, newChartActor)
	mux := http.NewServeMux()
	mux.Handle(p.app.Handler("/charts/{id}", chartPageTree, p.mount))
	mux.Handle(p.app.Assets())
	mux.Handle(p.app.Socket())
	p.Handler = mux
	return p
}

// show gives c to the actor of a new id and returns the id.
func (p *pages) show(ctx context.Context, c Chart) (string, error) {
	id := "c" + strconv.FormatInt(p.next.Add(1), 10)
	if _, err := (ChartActorRef{Key: id}).Show(p.app.Ctx(ctx), c); err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ids[id] = true
	return id, nil
}

// known returns an error for an id of no shown chart, so a request for it starts no actor.
func (p *pages) known(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.ids[id] {
		return fmt.Errorf("no chart %q", id)
	}
	return nil
}

// mount creates the view of a shown chart; an unknown id is an error.
func (p *pages) mount(params bennu.Params) (*chartView, error) {
	v := &chartView{id: params.PathValue("id")}
	return v, p.known(v.id)
}

// Init subscribes before it reads the chart, so no change between the two is lost.
func (v *chartView) Init(lv bennu.Ctx) error {
	if err := (ChartEventsTopic{Name: v.id}).Subscribe(lv, v); err != nil {
		return err
	}
	c, err := ChartActorRef{Key: v.id}.Get(lv)
	v.Chart = c
	return err
}

// More is the handler of the button: it asks the chart's actor for another bar.
func (v *chartView) More(lv bennu.Ctx) {
	if _, err := (ChartActorRef{Key: v.id}).AddBar(lv, len(v.Chart.Values)%7+1); err != nil {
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
