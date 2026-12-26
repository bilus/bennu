package main

import (
	"fmt"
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

	chart Chart
	shown bool // false until Show sets the chart
}

// ChartEvents tells the pages of a chart about its changes.
type ChartEvents interface {
	bennu.Topic
	Changed(lv bennu.Ctx, c Chart)
}

// Show sets the chart's title and bars.
func (a *ChartActor) Show(lv bennu.Ctx, c Chart) (Chart, error) {
	a.chart, a.shown = copyOf(c), true
	return a.announce(lv)
}

// Get returns the chart; it fails before Show.
func (a *ChartActor) Get(bennu.Ctx) (Chart, error) {
	if !a.shown {
		return Chart{}, fmt.Errorf("no chart %q", a.Key())
	}
	return copyOf(a.chart), nil
}

// AddBar appends a bar and returns the chart; it fails before Show.
func (a *ChartActor) AddBar(lv bennu.Ctx, value int) (Chart, error) {
	if !a.shown {
		return Chart{}, fmt.Errorf("no chart %q", a.Key())
	}
	a.chart.Values = append(a.chart.Values, value)
	return a.announce(lv)
}

// announce sends the chart to its pages and returns it.
func (a *ChartActor) announce(lv bennu.Ctx) (Chart, error) {
	c := copyOf(a.chart)
	_, err := ChartEventsTopic{Name: a.Key()}.Changed(lv, c)
	return c, err
}

func newChartActor(bennu.Ctx, string) (*ChartActor, error) {
	return &ChartActor{}, nil
}

// copyOf returns c with bars of its own, since a reply is not copied on its way to a page.
func copyOf(c Chart) Chart {
	return Chart{Title: c.Title, Values: slices.Clone(c.Values)}
}
