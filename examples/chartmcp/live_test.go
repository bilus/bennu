package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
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
}

// joinLivePage fetches the page at url and joins its container, as a browser does.
func joinLivePage(t *testing.T, url string) liveView {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`id="([^"]+)" data-phx-main data-phx-session="([^"]+)"`).FindStringSubmatch(string(body))
	if m == nil {
		t.Fatalf("no live container in %s", body)
	}
	origin := url[:strings.Index(url, "/charts/")]
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(origin, "http")+"/live/websocket?vsn=2.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	view := liveView{Conn: conn, topic: "lv:" + m[1]}
	join := fmt.Sprintf(`["1","1",%q,"phx_join",{"session":%q,"url":%q}]`, view.topic, m[2], url)
	if err := conn.WriteMessage(websocket.TextMessage, []byte(join)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, reply, err := conn.ReadMessage()
	if err != nil || !strings.Contains(string(reply), `"phx_reply"`) || !strings.Contains(string(reply), `"status":"ok"`) {
		t.Fatalf("the join's reply, read with %v, is %s; want a phx_reply with the status ok", err, reply)
	}
	return view
}

// countsUntil returns the bar counts that the view's diffs show, up to the first diff with want.
func (v liveView) countsUntil(want int) ([]int, error) {
	_ = v.SetReadDeadline(time.Now().Add(3 * time.Second)) // a failed deadline shows as a read error below
	var counts []int
	for {
		_, data, err := v.ReadMessage()
		if err != nil {
			return counts, fmt.Errorf("no diff with the count %d after the counts %v: %w", want, counts, err)
		}
		var frame [5]json.RawMessage
		var topic, count string
		var diff map[string]json.RawMessage
		if json.Unmarshal(data, &frame) != nil || json.Unmarshal(frame[2], &topic) != nil || topic != v.topic ||
			string(frame[3]) != `"diff"` || json.Unmarshal(frame[4], &diff) != nil || json.Unmarshal(diff["1"], &count) != nil {
			continue
		}
		n, err := strconv.Atoi(count)
		if err != nil {
			return counts, fmt.Errorf("the count %q of a diff is no number: %w", count, err)
		}
		if counts = append(counts, n); n == want {
			return counts, nil
		}
	}
}

func TestNewMCPServer_addBarUpdatesOpenViews(t *testing.T) {
	s := startCharts(t)
	shown := callTool(t, s, "show_chart", map[string]any{"title": "Revenue", "values": []int{3, 5, 2, 8, 6}})
	views := []liveView{joinLivePage(t, shown.URL), joinLivePage(t, shown.URL)}
	callTool(t, s, "add_bar", map[string]any{"id": shown.ID, "value": 4})
	for i, v := range views {
		if _, err := v.countsUntil(6); err != nil {
			t.Fatalf("view %d: %v", i, err)
		}
	}
}

func TestNewMCPServer_addBarLeavesOtherChart(t *testing.T) {
	s := startCharts(t)
	a := callTool(t, s, "show_chart", map[string]any{"title": "A", "values": []int{1}})
	b := callTool(t, s, "show_chart", map[string]any{"title": "B", "values": []int{2, 3, 4}})
	view := joinLivePage(t, a.URL)
	callTool(t, s, "add_bar", map[string]any{"id": b.ID, "value": 5}) // B now has 4 bars
	callTool(t, s, "add_bar", map[string]any{"id": a.ID, "value": 7}) // A now has 2 bars
	counts, err := view.countsUntil(2)
	if err != nil || slices.Contains(counts, 4) {
		t.Fatalf("the view of A saw the counts %v (%v); want A's count 2 and never B's count 4", counts, err)
	}
	if got := callTool(t, s, "get_chart", map[string]any{"id": b.ID}); !slices.Equal(got.Values, []int{2, 3, 4, 5}) {
		t.Fatalf("B has the values %v; want [2 3 4 5]", got.Values)
	}
}

func TestChartView_More_updatesOtherView(t *testing.T) {
	s := startCharts(t)
	shown := callTool(t, s, "show_chart", map[string]any{"title": "T", "values": []int{3, 5}})
	clicking, watching := joinLivePage(t, shown.URL), joinLivePage(t, shown.URL)
	click := fmt.Sprintf(`["1","2",%q,"event",{"type":"click","event":"More","value":{}}]`, clicking.topic)
	if err := clicking.WriteMessage(websocket.TextMessage, []byte(click)); err != nil {
		t.Fatal(err)
	}
	if _, err := watching.countsUntil(3); err != nil {
		t.Fatal(err)
	}
	if got := callTool(t, s, "get_chart", map[string]any{"id": shown.ID}); !slices.Equal(got.Values, []int{3, 5, 3}) {
		t.Fatalf("after the click get_chart has the values %v; want [3 5 3]", got.Values)
	}
}
