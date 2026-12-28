package main

import (
	"context"
	_ "embed"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	viewURI  = "ui://chartmcp/view"
	viewMIME = "text/html;profile=mcp-app"
)

// viewHTML is the MCP Apps view, which the host renders in its sandbox.
//
//go:embed view.html
var viewHTML string

// viewMeta ties a tool to the view, so the host shows the tool's result in it.
func viewMeta() mcp.Meta {
	return mcp.Meta{
		"ui": map[string]any{"resourceUri": viewURI},
		// NOTE: hosts that predate the 2026-01-26 spec read only this flat key.
		"ui/resourceUri": viewURI,
		// The Codex desktop app reads its preferred display mode from this key.
		"openai/ui": map[string]any{"preferredModelDisplayMode": "fullscreen"},
	}
}

// addChartView registers the view as a ui:// resource that may reach the page server at pageOrigin.
func addChartView(server *mcp.Server, pageOrigin string) {
	// The view loads the App class from unpkg, and bennu's scripts, the
	// chart's page and its socket from the page server.
	csp := map[string]any{
		"resourceDomains": []string{"https://unpkg.com", pageOrigin},
		"connectDomains":  []string{pageOrigin, strings.Replace(pageOrigin, "http:", "ws:", 1)},
	}
	meta := mcp.Meta{
		"ui": map[string]any{"csp": csp},
		// The Codex desktop app lets a view reach 127.0.0.1 only with this permission.
		"openai/ui": map[string]any{
			"permissions":          map[string]any{"loopbackNetwork": map[string]any{}},
			"preferredDisplayMode": "fullscreen",
		},
	}
	resource := &mcp.Resource{URI: viewURI, Name: "Chart view", MIMEType: viewMIME, Meta: meta}
	server.AddResource(resource, func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		contents := &mcp.ResourceContents{URI: viewURI, MIMEType: viewMIME, Text: viewHTML, Meta: meta}
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{contents}}, nil
	})
}
