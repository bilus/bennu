package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// startCharts serves chartmcp's pages and connects an MCP client to its tools.
func startCharts(t *testing.T) *mcp.ClientSession {
	t.Helper()
	p := testPages(t)
	pageServer := httptest.NewServer(p)
	t.Cleanup(pageServer.Close)
	clientSide, serverSide := mcp.NewInMemoryTransports()
	server := newMCPServer(p, pageServer.URL)
	go func() { _ = server.Run(t.Context(), serverSide) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(t.Context(), clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// toolError returns the text of a refused tool call, or "" for a success.
func toolError(ctx context.Context, s *mcp.ClientSession, name string, args map[string]any) string {
	res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return err.Error()
	}
	if !res.IsError {
		return ""
	}
	text, _ := json.Marshal(res.Content)
	return string(text)
}

// callTool returns the structured result of a tool call that must succeed.
func callTool(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) chartState {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("%s: %v %+v", name, err, res)
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var out chartState
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestNewMCPServer_toolResults(t *testing.T) {
	s := startCharts(t)
	shown := callTool(t, s, "show_chart", map[string]any{"title": "Revenue", "values": []int{3, 5}})
	if shown.ID == "" || !strings.HasSuffix(shown.URL, "/charts/"+shown.ID) || !strings.Contains(shown.SVG, "Revenue") {
		t.Fatalf("show_chart = %+v; want an id, the URL of its page and a drawing with the title", shown)
	}
	added := callTool(t, s, "add_bar", map[string]any{"id": shown.ID, "value": 4})
	got := callTool(t, s, "get_chart", map[string]any{"id": shown.ID})
	want := []int{3, 5, 4}
	if !slices.Equal(added.Values, want) || !slices.Equal(got.Values, want) || got.Title != "Revenue" || got.URL != shown.URL {
		t.Fatalf("add_bar = %+v and get_chart = %+v; want the values %v of Revenue at %s", added, got, want, shown.URL)
	}
}

func TestNewMCPServer_errorOnUnknownChart(t *testing.T) {
	s := startCharts(t)
	for tool, args := range map[string]map[string]any{
		"get_chart": {"id": "c99"},
		"add_bar":   {"id": "c99", "value": 1},
	} {
		if got := toolError(t.Context(), s, tool, args); !strings.Contains(got, `no chart \"c99\"`) {
			t.Errorf("%s of an unknown chart = %q; want the error no chart \"c99\"", tool, got)
		}
	}
}

func TestNewMCPServer_errorOnInexactValue(t *testing.T) {
	s := startCharts(t)
	shown := callTool(t, s, "show_chart", map[string]any{"title": "T", "values": []int{1}})
	refused := []struct {
		tool string
		args map[string]any
	}{
		{"add_bar", map[string]any{"id": shown.ID, "value": int64(1 << 53)}},
		{"add_bar", map[string]any{"id": shown.ID, "value": int64(-1 << 53)}},
		{"show_chart", map[string]any{"title": "T", "values": []int64{1 << 53}}},
	}
	for _, r := range refused {
		if got := toolError(t.Context(), s, r.tool, r.args); !strings.Contains(got, "is outside") {
			t.Errorf("%s %v = %q; want the error of a value outside the exact range", r.tool, r.args, got)
		}
	}
	if got := callTool(t, s, "get_chart", map[string]any{"id": shown.ID}); !slices.Equal(got.Values, []int{1}) {
		t.Fatalf("after the refused calls the chart has the values %v; want [1]", got.Values)
	}
}
