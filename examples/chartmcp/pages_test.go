package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// get returns the status and body of a page of the server.
func get(t *testing.T, server *httptest.Server, path string) (int, string) {
	t.Helper()
	resp, err := http.Get(server.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

func TestPages_show_pageDrawsBars(t *testing.T) {
	p := testPages(t)
	server := httptest.NewServer(p)
	defer server.Close()
	id, err := p.show(t.Context(), Chart{Title: "Sales", Values: []int{3, 5}})
	if err != nil {
		t.Fatal(err)
	}

	status, body := get(t, server, "/charts/"+id)

	if status != http.StatusOK || !strings.Contains(body, "Sales") || strings.Count(body, "<rect") != 2 {
		t.Fatalf("GET /charts/%s: status %d, %d bars, body %q; want 200, the title and 2 bars", id, status, strings.Count(body, "<rect"), body)
	}
}

func TestPages_mount_unknownChart(t *testing.T) {
	p := testPages(t)
	server := httptest.NewServer(p)
	defer server.Close()

	status, _ := get(t, server, "/charts/c9")

	if status == http.StatusOK {
		t.Fatal("GET /charts/c9: status 200 for a chart that was never shown")
	}
	if _, err := p.chart("c9"); err == nil || !strings.Contains(err.Error(), `no chart "c9"`) {
		t.Fatalf("chart(c9) returned %v; want the error of a chart that was never shown", err)
	}
}

// testPages returns the chart pages and fails the test on an error.
func testPages(t *testing.T) *pages {
	t.Helper()
	p, err := newPages()
	if err != nil {
		t.Fatal(err)
	}
	return p
}
