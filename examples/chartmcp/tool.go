package main

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// chartInput is what the agent passes to show_chart.
type chartInput struct {
	Title  string `json:"title" jsonschema:"the chart's title"`
	Values []int  `json:"values" jsonschema:"one bar per value, in order"`
}

// barInput is what the agent passes to add_bar.
type barInput struct {
	ID    string `json:"id" jsonschema:"the chart's id, from show_chart"`
	Value int    `json:"value" jsonschema:"the new bar's value"`
}

// idInput is what the agent passes to get_chart.
type idInput struct {
	ID string `json:"id" jsonschema:"the chart's id, from show_chart"`
}

// chartState is the structured result of every tool: the chart and the URL of its live page.
type chartState struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Values []int  `json:"values"`
	SVG    string `json:"svg"`
	URL    string `json:"url"`
}

// newMCPServer returns the MCP server whose tools show and change p's charts, served at pageOrigin.
func newMCPServer(p *pages, pageOrigin string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "chartmcp", Version: "0.1.0"}, nil)
	state := func(id string, c Chart) (*mcp.CallToolResult, chartState, error) {
		out := chartState{ID: id, Title: c.Title, Values: c.Values, SVG: barsSVG(c.Title, c.Values), URL: pageOrigin + "/charts/" + id}
		text := fmt.Sprintf("Chart %s %q has the values %v. Live page: %s", id, c.Title, c.Values, out.URL)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, out, nil
	}
	show := &mcp.Tool{
		Name:        "show_chart",
		Description: "Show a bar chart in the conversation. The view offers full screen, where the chart is a live page.",
		Meta:        viewMeta(),
	}
	mcp.AddTool(server, show, func(ctx context.Context, _ *mcp.CallToolRequest, in chartInput) (*mcp.CallToolResult, chartState, error) {
		c := Chart{Title: in.Title, Values: in.Values}
		for _, v := range c.Values {
			if err := checkValue(v); err != nil {
				return nil, chartState{}, err
			}
		}
		id, err := p.show(ctx, c)
		if err != nil {
			return nil, chartState{}, err
		}
		return state(id, c)
	})
	add := &mcp.Tool{Name: "add_bar", Description: "Add a bar to a shown chart. Every open view of the chart updates."}
	mcp.AddTool(server, add, func(ctx context.Context, _ *mcp.CallToolRequest, in barInput) (*mcp.CallToolResult, chartState, error) {
		ref, err := p.chart(in.ID)
		if err == nil {
			err = checkValue(in.Value)
		}
		if err != nil {
			return nil, chartState{}, err
		}
		c, err := ref.AddBar(p.app.Ctx(ctx), in.Value)
		if err != nil {
			return nil, chartState{}, err
		}
		return state(in.ID, c)
	})
	get := &mcp.Tool{Name: "get_chart", Description: "Read a shown chart's title and values, with the changes made in its views."}
	mcp.AddTool(server, get, func(ctx context.Context, _ *mcp.CallToolRequest, in idInput) (*mcp.CallToolResult, chartState, error) {
		ref, err := p.chart(in.ID)
		if err != nil {
			return nil, chartState{}, err
		}
		c, err := ref.Get(p.app.Ctx(ctx))
		if err != nil {
			return nil, chartState{}, err
		}
		return state(in.ID, c)
	})
	addChartView(server, pageOrigin)
	return server
}

// checkValue refuses a bar value that a JSON number cannot hold exactly.
func checkValue(v int) error {
	const exact int64 = 1 << 53 // a float64 holds every integer up to this one without loss
	if int64(v) >= exact || int64(v) <= -exact {
		return fmt.Errorf("the bar value %d is outside -(2^53-1) to 2^53-1", v)
	}
	return nil
}
