package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestNewMCPServer_viewResource(t *testing.T) {
	s := startCharts(t)
	tools, err := s.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	tied := map[string]any{}
	for _, tool := range tools.Tools {
		if ui, ok := tool.Meta["ui"].(map[string]any); ok {
			tied[tool.Name] = ui["resourceUri"]
		}
	}
	if len(tied) != 1 || tied["show_chart"] != viewURI {
		t.Fatalf("the tools tied to a view are %v; want show_chart alone, tied to %s", tied, viewURI)
	}
	res, err := s.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: viewURI})
	if err != nil || len(res.Contents) != 1 {
		t.Fatalf("ReadResource = %+v, %v; want one document", res, err)
	}
	view := res.Contents[0]
	if view.MIMEType != viewMIME || !strings.Contains(view.Text, `<div id="live">`) {
		t.Fatalf("the view has the type %q and the text %.80q; want an MCP App page with the place of the live chart", view.MIMEType, view.Text)
	}
}

func TestAdmitSandbox_socketFromSandboxOrigin(t *testing.T) {
	server := httptest.NewServer(testPages(t))
	defer server.Close()
	socket := "ws" + strings.TrimPrefix(server.URL, "http") + "/live/websocket?vsn=2.0.0"
	const sandbox = "https://abc123.claudemcpcontent.com"
	origins := map[string]bool{
		sandbox: true,
		"https://abc.web-sandbox.oaiusercontent.com":  true,
		"https://claudemcpcontent.com.example":        false,
		"https://evil-web-sandbox.oaiusercontent.com": false,
	}
	for origin, admitted := range origins {
		conn, _, err := websocket.DefaultDialer.Dial(socket, http.Header{"Origin": {origin}})
		if err == nil {
			_ = conn.Close()
		}
		if (err == nil) != admitted {
			t.Errorf("a socket from %s: %v; want admitted = %v", origin, err, admitted)
		}
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/assets/phoenix.min.js", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", sandbox)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if got := resp.Header.Get("Access-Control-Allow-Origin"); resp.StatusCode != http.StatusOK || got != sandbox {
		t.Fatalf("a script read from the sandbox has the status %d and allows %q; want 200 and %s", resp.StatusCode, got, sandbox)
	}
}
