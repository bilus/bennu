package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// liveView is a joined page, as a browser holds it: its socket and its topic.
type liveView struct {
	*websocket.Conn

	topic string
	sent  int //exhaustruct:optional
}

// startCounters serves the counter pages and returns the server with one new counter's path.
func startCounters(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	pages, err := newCounters()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(pages)
	t.Cleanup(server.Close)
	return server, newCounter(t, server)
}

// newCounter asks the server for a new counter and returns the path of its page.
func newCounter(t *testing.T, server *httptest.Server) string {
	t.Helper()
	client := &http.Client{Transport: nil, Jar: nil, Timeout: 0, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(server.URL + "/counters/new")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("GET /counters/new: status %d; want a redirect", resp.StatusCode)
	}
	return resp.Header.Get("Location")
}

// get returns the status and body of a page of the server.
func get(t *testing.T, server *httptest.Server, path string) (int, string) {
	t.Helper()
	resp, err := http.Get(server.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck // the test has read the body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

// shownCount returns the count in a page's markup.
func shownCount(t *testing.T, server *httptest.Server, path string) string {
	t.Helper()
	status, body := get(t, server, path)
	m := regexp.MustCompile(`<output class="count"[^>]*>(-?\d+)</output>`).FindStringSubmatch(body)
	if status != http.StatusOK || m == nil {
		t.Fatalf("GET %s: status %d and no count in %q", path, status, body)
	}
	return m[1]
}

// join fetches the page at path and joins its container, as a browser does.
func join(t *testing.T, server *httptest.Server, path string) *liveView {
	t.Helper()
	_, body := get(t, server, path)
	m := regexp.MustCompile(`id="([^"]+)" data-phx-main data-phx-session="([^"]+)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no live container in %s", body)
	}
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/live/websocket?vsn=2.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	view := &liveView{Conn: conn, topic: "lv:" + m[1]}
	view.write(t, "phx_join", fmt.Sprintf(`{"session":%q,"url":%q}`, m[2], server.URL+path))
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, reply, err := conn.ReadMessage()
	if err != nil || !strings.Contains(string(reply), `"status":"ok"`) {
		t.Fatalf("the join's reply, read with %v, is %s; want the status ok", err, reply)
	}
	return view
}

// write sends one frame of the view's topic.
func (v *liveView) write(t *testing.T, event, payload string) {
	t.Helper()
	v.sent++
	frame := fmt.Sprintf(`["1","%d",%q,%q,%s]`, v.sent, v.topic, event, payload)
	if err := v.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
		t.Fatal(err)
	}
}

// click presses the button of the named handler.
func (v *liveView) click(t *testing.T, handler string) {
	t.Helper()
	v.write(t, "event", fmt.Sprintf(`{"type":"click","event":%q,"value":{}}`, handler))
}

// waitForCount reads the view's diffs up to the first one that shows want.
func (v *liveView) waitForCount(t *testing.T, want int) {
	t.Helper()
	_ = v.SetReadDeadline(time.Now().Add(3 * time.Second)) // a failed deadline shows as a read error below
	var seen []string
	for {
		_, data, err := v.ReadMessage()
		if err != nil {
			t.Fatalf("no diff with the count %d after the values %v: %v", want, seen, err)
		}
		var frame [5]json.RawMessage
		var diff map[string]json.RawMessage
		if json.Unmarshal(data, &frame) != nil || string(frame[3]) != `"diff"` || json.Unmarshal(frame[4], &diff) != nil {
			continue
		}
		for _, raw := range diff {
			var text string
			if json.Unmarshal(raw, &text) != nil {
				continue
			}
			if seen = append(seen, text); text == strconv.Itoa(want) {
				return
			}
		}
	}
}

func TestCounters_serveNew_redirectsToNewCounter(t *testing.T) {
	server, first := startCounters(t)
	second := newCounter(t, server)
	if first != "/counters/1" || second != "/counters/2" {
		t.Fatalf("two new counters are at %q and %q; want /counters/1 and /counters/2", first, second)
	}
	if got := shownCount(t, server, second); got != "0" {
		t.Fatalf("a new counter shows %s; want 0", got)
	}
}

func TestCounterView_Init_keepsCountAfterViewRestart(t *testing.T) {
	server, path := startCounters(t)
	view := join(t, server, path)
	view.click(t, "Inc")
	view.click(t, "Inc")
	view.waitForCount(t, 2)
	if err := view.Close(); err != nil {
		t.Fatal(err)
	}

	if got := shownCount(t, server, path); got != "2" {
		t.Fatalf("the page shows %s after its view ended; want the kept count 2", got)
	}
	again := join(t, server, path)
	again.click(t, "Inc")
	again.waitForCount(t, 3)
}

func TestCounterView_Init_separateCountPerID(t *testing.T) {
	server, path := startCounters(t)
	other := newCounter(t, server)
	view := join(t, server, path)
	view.click(t, "Dec")
	view.waitForCount(t, -1)
	if got := shownCount(t, server, other); got != "0" {
		t.Fatalf("counter %s shows %s after a click on %s; want 0", other, got, path)
	}
}

func TestCounterView_Init_startsCounterOfAnyID(t *testing.T) {
	server, _ := startCounters(t)
	if got := shownCount(t, server, "/counters/9"); got != "0" {
		t.Fatalf("the page of an id without a counter shows %s; want a new counter at 0", got)
	}
}

func TestCounterView_Init_sharesCounterAmongViews(t *testing.T) {
	server, path := startCounters(t)
	first, second := join(t, server, path), join(t, server, path)
	first.click(t, "Inc")
	second.waitForCount(t, 1)
	second.click(t, "Inc")
	first.waitForCount(t, 2)
	first.click(t, "Reset")
	second.waitForCount(t, 0)
}
