// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package bennu_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"
	"github.com/gorilla/websocket"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/devtool"
	testactor "github.com/bilus/bennu/internal/test/actor"
	testfixtures "github.com/bilus/bennu/internal/test/fixtures"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/internal/wire"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

// devServer serves /probe with an optional warning at OnMount and application options.
func devServer(t *testing.T, warn bool, opts ...bennu.AppOption) *httptest.Server {
	t.Helper()
	app := newApp(t, opts...)
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/probe", testfixtures.DevProbePage, func(bennu.Params) (*testfixtures.DevProbe, error) {
		return &testfixtures.DevProbe{Left: 2, WarnsAtMount: warn}, nil
	}))
	mux.Handle(app.Socket())
	mux.Handle(app.Assets())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// fetch GETs url and returns its body, failing the test on a non-200 response.
func fetch(t *testing.T, url string) string {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s answered %d", url, res.StatusCode)
	}
	return string(body)
}

// dial connects to the test server's live WebSocket endpoint.
func dial(t *testing.T, srv *httptest.Server) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(
		"ws"+strings.TrimPrefix(srv.URL, "http")+"/live/websocket?vsn=2.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// send writes a JSON frame as a WebSocket text message.
func send(t *testing.T, conn *websocket.Conn, frame string) {
	t.Helper()
	if err := conn.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
		t.Fatal(err)
	}
}

// readFrame waits up to two seconds for a frame on topic, skipping other topics.
func readFrame(t *testing.T, conn *websocket.Conn, topic string) wire.Frame {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("no frame on %s: %v", topic, err)
		}
		var f wire.Frame
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatal(err)
		}
		if f.Topic == topic {
			return f
		}
	}
}

// joinProbe fetches the probe page, sends its join and returns its topic.
func joinProbe(t *testing.T, srv *httptest.Server, conn *websocket.Conn) string {
	t.Helper()
	id, session := deadRender(t, srv.URL+"/probe")
	send(t, conn, fmt.Sprintf(`["2","2","lv:%s","phx_join",{"session":%q,"url":%q}]`, id, session, srv.URL+"/probe"))
	return "lv:" + id
}

// click sends a click event to the probe's topic.
func click(t *testing.T, conn *websocket.Conn, topic, event string) {
	t.Helper()
	send(t, conn, fmt.Sprintf(`["2","3",%q,"event",{"type":"click","event":%q,"value":{}}]`, topic, event))
}

// joinDevtools joins the devtools container in the probe page's body with
// its session token and returns the container's topic.
func joinDevtools(t *testing.T, srv *httptest.Server, conn *websocket.Conn, body string) string {
	t.Helper()
	id := match(t, `<div id="(phx-[^"]+)" style=`, []byte(body))
	session := match(t, `<div id="phx-[^"]+" style="[^"]*" data-phx-session="([^"]+)"`, []byte(body))
	send(t, conn, fmt.Sprintf(`["1","1","lv:%s","phx_join",{"session":%q,"url":%q}]`, id, session, srv.URL+"/probe"))
	return "lv:" + id
}

// readFrameContaining reads the topic's frames up to the first one with text in its payload.
func readFrameContaining(t *testing.T, conn *websocket.Conn, topic, text string) wire.Frame {
	t.Helper()
	for {
		if f := readFrame(t, conn, topic); strings.Contains(string(f.Payload), text) {
			return f
		}
	}
}

// openEventsTab opens the devtools panel with the list of events.
func openEventsTab(t *testing.T, conn *websocket.Conn, devTopic string) {
	t.Helper()
	for _, event := range []string{"Toggle", "ListEvents"} {
		click(t, conn, devTopic, event)
		readFrame(t, conn, devTopic)
	}
}

// TestDevelopmentModeSmoke checks devtools placement, independent joins
// and delivery of a mount warning as a diff.
func TestDevelopmentModeSmoke(t *testing.T) {
	srv := devServer(t, true, devtool.Enable())
	body := fetch(t, srv.URL+"/probe")
	devtools, main := strings.Index(body, `id="bennu-devtools"`), strings.Index(body, "data-phx-main")
	if devtools < 0 || main < devtools || strings.Count(body, "data-phx-main") != 1 {
		t.Fatalf("the dead render has no devtools before the page: %s", body)
	}
	conn := dial(t, srv)
	devTopic := joinDevtools(t, srv, conn, body)
	if f := readFrame(t, conn, devTopic); f.Event != "phx_reply" || !strings.Contains(string(f.Payload), `"status":"ok"`) ||
		!strings.Contains(string(f.Payload), "bennu-devtools") {
		t.Fatalf("the devtools join answered %s %s", f.Event, f.Payload)
	}
	topic := joinProbe(t, srv, conn)
	if f := readFrame(t, conn, topic); f.Event != "phx_reply" || !strings.Contains(string(f.Payload), `"status":"ok"`) {
		t.Fatalf("the page join answered %s %s", f.Event, f.Payload)
	}
	if f := readFrameContaining(t, conn, devTopic, "mounted"); f.Event != "diff" {
		t.Fatalf("devtools got %s %s, want a diff with the mount's warning", f.Event, f.Payload)
	}
}

// TestNoDevtoolsWithoutDevelopmentMode checks that the default application
// renders a single page container without devtools.
func TestNoDevtoolsWithoutDevelopmentMode(t *testing.T) {
	srv := devServer(t, true)
	if body := fetch(t, srv.URL+"/probe"); strings.Contains(body, "bennu-devtools") || strings.Count(body, "data-phx-session") != 1 {
		t.Fatalf("a page without development mode rendered devtools: %s", body)
	}
}

// TestDevtoolsShowsACrash checks that a handler panic produces an ok reply
// for the page, so the client keeps it, and a crash report diff for devtools.
func TestDevtoolsShowsACrash(t *testing.T) {
	srv := devServer(t, false, devtool.Enable())
	conn := dial(t, srv)
	devTopic := joinDevtools(t, srv, conn, fetch(t, srv.URL+"/probe"))
	readFrame(t, conn, devTopic)
	topic := joinProbe(t, srv, conn)
	readFrame(t, conn, topic)
	click(t, conn, topic, "Boom")
	if f := readFrame(t, conn, topic); f.Event != "phx_reply" || !strings.Contains(string(f.Payload), `"status":"ok"`) {
		t.Fatalf("the crash answered %s %s, want an ok reply", f.Event, f.Payload)
	}
	f := readFrameContaining(t, conn, devTopic, "bennu-devtools-crash")
	if p := string(f.Payload); f.Event != "diff" || !strings.Contains(p, "panic: boom") ||
		!strings.Contains(p, "Boom") || !strings.Contains(p, "fixtures.go") {
		t.Fatalf("devtools got %s %s, want a diff with the crash report", f.Event, f.Payload)
	}
	// A panic's frames have no column.
	if at := regexp.MustCompile(`fixtures\.go:\d+:\d`).FindString(string(f.Payload)); at != "" {
		t.Fatalf("devtools shows the frame %s, want a line without a column", at)
	}
}

// TestDevtoolsJoinKeepsADeadRenderCrash requires the join reply to contain
// the dead render's crash text from devtools' session.
func TestDevtoolsJoinKeepsADeadRenderCrash(t *testing.T) {
	srv := failingServer(t, true, devtool.Enable())
	_, body := get(t, srv.URL+"/probe")
	conn := dial(t, srv)
	devTopic := joinDevtools(t, srv, conn, body)
	if f := readFrame(t, conn, devTopic); f.Event != "phx_reply" || !strings.Contains(string(f.Payload), "panic: boom") {
		t.Fatalf("the devtools join answered %s %s, want the dead render's crash", f.Event, f.Payload)
	}
}

// TestJoinCrashRepliesJoinCrashed checks the error reply for a failed connected mount.
func TestJoinCrashRepliesJoinCrashed(t *testing.T) {
	app := newApp(t)
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/probe", testfixtures.DevProbePage, func(p bennu.Params) (*testfixtures.DevProbe, error) {
		if p.Connected() {
			return nil, errors.New("no database")
		}
		return testfixtures.NewDevProbe(), nil
	}))
	mux.Handle(app.Socket())
	srv := httptest.NewServer(mux)
	defer srv.Close()
	conn := dial(t, srv)
	topic := joinProbe(t, srv, conn)
	f := readFrame(t, conn, topic)
	if want := `{"status":"error","response":{"reason":"join crashed"}}`; f.Event != "phx_reply" || string(f.Payload) != want {
		t.Fatalf("a crashed join answered %s %s, want phx_reply %s", f.Event, f.Payload, want)
	}
}

// TestDevtoolsShowsAJoinCrash checks that in development mode a page's
// failed join gets an empty page and devtools gets the crash.
func TestDevtoolsShowsAJoinCrash(t *testing.T) {
	app := newApp(t, devtool.Enable())
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/probe", testfixtures.DevProbePage, func(p bennu.Params) (*testfixtures.DevProbe, error) {
		if p.Connected() {
			return nil, errors.New("no database")
		}
		return testfixtures.NewDevProbe(), nil
	}))
	mux.Handle(app.Socket())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	conn := dial(t, srv)
	devTopic := joinDevtools(t, srv, conn, fetch(t, srv.URL+"/probe"))
	readFrame(t, conn, devTopic)
	topic := joinProbe(t, srv, conn)
	f := readFrame(t, conn, topic)
	if want := `{"status":"ok","response":{"rendered":{"s":[""]},"liveview_version":"1.2.8"}}`; f.Event != "phx_reply" || string(f.Payload) != want {
		t.Fatalf("the crashed join answered %s %s, want phx_reply %s", f.Event, f.Payload, want)
	}
	if f := readFrameContaining(t, conn, devTopic, "bennu-devtools-crash"); f.Event != "diff" || !strings.Contains(string(f.Payload), "mount: no database") {
		t.Fatalf("devtools got %s %s, want a diff with the join's crash", f.Event, f.Payload)
	}
}

// TestDevtoolsShowsThePlaceOfAValuesError checks that devtools lists the
// place of a templ.Error from a failed render, with its column.
func TestDevtoolsShowsThePlaceOfAValuesError(t *testing.T) {
	app := newApp(t, devtool.Enable())
	mux := http.NewServeMux()
	page := func(lv bennu.Ctx, p *testfixtures.DevProbe) (*tree.Tree, error) {
		if lv.Connected() {
			return nil, templ.Error{Err: errors.New("no title"), FileName: "page.templ", Line: 6, Col: 29}
		}
		return testfixtures.DevProbePage(lv, p)
	}
	mux.Handle(app.Handler("/probe", page, func(bennu.Params) (*testfixtures.DevProbe, error) {
		return testfixtures.NewDevProbe(), nil
	}))
	mux.Handle(app.Socket())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	conn := dial(t, srv)
	devTopic := joinDevtools(t, srv, conn, fetch(t, srv.URL+"/probe"))
	readFrame(t, conn, devTopic)
	joinProbe(t, srv, conn)
	f := readFrameContaining(t, conn, devTopic, "bennu-devtools-crash")
	if p := string(f.Payload); f.Event != "diff" || !strings.Contains(p, "no title") || !strings.Contains(p, "page.templ:6:29") {
		t.Fatalf("devtools got %s %s, want a diff with the error and page.templ:6:29", f.Event, f.Payload)
	}
}

// TestDevtoolsShowsAnInvalidEvent requires a page crash for an undecodable
// form value and a devtools diff identifying the error and client event phase.
func TestDevtoolsShowsAnInvalidEvent(t *testing.T) {
	srv := devServer(t, false, devtool.Enable())
	conn := dial(t, srv)
	devTopic := joinDevtools(t, srv, conn, fetch(t, srv.URL+"/probe"))
	readFrame(t, conn, devTopic)
	topic := joinProbe(t, srv, conn)
	readFrame(t, conn, topic)
	send(t, conn, fmt.Sprintf(`["2","3",%q,"event",{"type":"form","event":"Warn","value":"%%zz"}]`, topic))
	if f := readFrame(t, conn, topic); f.Event != "phx_reply" || !strings.Contains(string(f.Payload), `"status":"ok"`) {
		t.Fatalf("the invalid event answered %s %s, want an ok reply", f.Event, f.Payload)
	}
	f := readFrameContaining(t, conn, devTopic, "event form value")
	if p := string(f.Payload); f.Event != "diff" || !strings.Contains(p, "client event") {
		t.Fatalf("devtools got %s %s, want a diff with the decoding error", f.Event, f.Payload)
	}
}

// TestDevtoolsJoinCrashStaysAnError checks that devtools' own failed join
// still gets the error reply, so the client rejoins it.
func TestDevtoolsJoinCrashStaysAnError(t *testing.T) {
	app := newApp(t, bennu.WithDevTools(testfixtures.DevProbePage, func(p bennu.Params) (*testfixtures.DevProbe, error) {
		if p.Connected() {
			return nil, errors.New("devtools down")
		}
		return testfixtures.NewDevProbe(), nil
	}))
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/probe", testfixtures.DevProbePage, func(bennu.Params) (*testfixtures.DevProbe, error) {
		return testfixtures.NewDevProbe(), nil
	}))
	mux.Handle(app.Socket())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	conn := dial(t, srv)
	devTopic := joinDevtools(t, srv, conn, fetch(t, srv.URL+"/probe"))
	f := readFrame(t, conn, devTopic)
	if want := `{"status":"error","response":{"reason":"join crashed"}}`; f.Event != "phx_reply" || string(f.Payload) != want {
		t.Fatalf("devtools' crashed join answered %s %s, want phx_reply %s", f.Event, f.Payload, want)
	}
}

func TestEnable_listsEventsOfThePage(t *testing.T) {
	srv := devServer(t, false, devtool.Enable())
	conn := dial(t, srv)
	devTopic := joinDevtools(t, srv, conn, fetch(t, srv.URL+"/probe"))
	readFrame(t, conn, devTopic)
	openEventsTab(t, conn, devTopic)
	topic := joinProbe(t, srv, conn)
	if p := string(readFrame(t, conn, devTopic).Payload); !strings.Contains(p, `"join"`) || !strings.Contains(p, "/probe") {
		t.Fatalf("devtools got %s; want a diff with the page's join", p)
	}
	click(t, conn, topic, "Warn")
	if p := string(readFrame(t, conn, devTopic).Payload); !strings.Contains(p, `"client"`) || !strings.Contains(p, "Warn") {
		t.Fatalf("devtools got %s; want a diff with the page's click", p)
	}
}

// warningList is the state of a devtools view with OnWarn and OnDown alone.
type warningList struct{ last string }

func (l *warningList) OnWarn(_ bennu.Ctx, warnings []bennu.Warning) { l.last = warnings[0].Message }

func (l *warningList) OnDown(bennu.Ctx, *bennu.CrashReport) {}

func TestWithDevTools_ignoresEventsWithoutMethod(t *testing.T) {
	srv := devServer(t, false, bennu.WithDevTools(func(_ bennu.Ctx, l *warningList) (*tree.Tree, error) {
		return tree.New([]string{"<p>" + l.last + "</p>"}), nil
	}, func(bennu.Params) (*warningList, error) { return &warningList{last: ""}, nil }))
	conn := dial(t, srv)
	devTopic := joinDevtools(t, srv, conn, fetch(t, srv.URL+"/probe"))
	readFrame(t, conn, devTopic)
	click(t, conn, joinProbe(t, srv, conn), "Warn")
	readFrameContaining(t, conn, devTopic, "low stock")
}

// totalPage is a page whose OnMount calls a tally.
type totalPage struct {
	tally testactor.TallyRef
	total int
}

func (p *totalPage) OnMount(lv bennu.Ctx, _ bennu.Params) (err error) {
	p.total, err = p.tally.Total(lv)
	return err
}

func TestWithGlobalViewDebugEvents_listsActorOfAnotherApp(t *testing.T) {
	for name, tt := range map[string]struct {
		there bennu.AppOption // the option of the app with the tally
		want  string          // the kind of the first event in devtools; the tally's call ends before the page's join
	}{
		"with":    {there: bennu.WithGlobalViewDebugEvents(), want: `"call"`},
		"without": {there: devtool.Enable(), want: `"join"`},
	} {
		t.Run(name, func(t *testing.T) {
			transport := test.NewTransport()
			here := newApp(t, bennu.WithBus(bus.Network(transport)), devtool.Enable(), bennu.WithGlobalViewDebugEvents())
			there := newApp(t, bennu.WithBus(bus.Network(transport.Peer())), tt.there)
			far := tallyIn(t, there)
			mux := http.NewServeMux()
			mux.Handle(here.Handler("/probe", func(_ bennu.Ctx, p *totalPage) (*tree.Tree, error) {
				return tree.New([]string{fmt.Sprintf("<p>%d</p>", p.total)}), nil
			}, func(bennu.Params) (*totalPage, error) {
				return &totalPage{tally: far, total: 0}, nil
			}))
			mux.Handle(here.Socket())
			srv := httptest.NewServer(mux)
			t.Cleanup(srv.Close)
			conn := dial(t, srv)
			devTopic := joinDevtools(t, srv, conn, fetch(t, srv.URL+"/probe"))
			readFrame(t, conn, devTopic)
			openEventsTab(t, conn, devTopic)
			joinProbe(t, srv, conn)
			if p := string(readFrame(t, conn, devTopic).Payload); !strings.Contains(p, tt.want) {
				t.Fatalf("devtools got %s; want a diff with the kind %s", p, tt.want)
			}
		})
	}
}
