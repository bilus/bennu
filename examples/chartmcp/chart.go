package main

import (
	"slices"

	"github.com/bilus/bennu"
)

// Chart is a title with the values of its bars.
type Chart struct {
	Title  string
	Values []int
}

// ChartActor owns one chart, so every page of the chart's id shows the same bars.
type ChartActor struct {
	bennu.Actor

	id    string // names the chart's topic
	chart Chart
}

// ChartEvents tells the pages of a chart about its changes.
type ChartEvents interface {
	bennu.Topic
	Changed(lv bennu.Ctx, c Chart)
}

// Get returns the chart.
func (a *ChartActor) Get(bennu.Ctx) (Chart, error) { return copyOf(a.chart), nil }

// AddBar appends a bar and returns the chart.
func (a *ChartActor) AddBar(lv bennu.Ctx, value int) (Chart, error) {
	a.chart.Values = append(a.chart.Values, value)
	return a.announce(lv)
}

// announce sends the chart to its pages and returns it.
func (a *ChartActor) announce(lv bennu.Ctx) (Chart, error) {
	c := copyOf(a.chart)
	_, err := ChartEventsTopic{Name: a.id}.Changed(lv, c)
	return c, err
}

// newChartActor creates the actor of the chart id, with a copy of c.
func newChartActor(id string, c Chart) *ChartActor {
	return &ChartActor{id: id, chart: copyOf(c)}
}

// copyOf returns c with bars of its own, since a reply is not copied on its way to a page.
func copyOf(c Chart) Chart {
	return Chart{Title: c.Title, Values: slices.Clone(c.Values)}
}
