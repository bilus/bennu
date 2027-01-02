package bennu_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bilus/bennu"
	testactor "github.com/bilus/bennu/internal/test/actor"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/livegen"
	"github.com/bilus/bennu/test"
)

// visitor is a view whose OnUnmount records its call in the book, after a call to the tally.
type visitor struct {
	bennu.Actor

	book  *guestbook
	tally testactor.TallyRef
	// fault names the connected view's method that fails: "OnMount", "OnParams", "render", "OnUnmount", or "" for none.
	fault  string
	joined chan<- bennu.PID
}

var errFault = errors.New("scripted fault")

func (v *visitor) OnMount(lv bennu.Ctx, _ bennu.Params) error {
	if !lv.Connected() {
		return nil
	}
	if v.fault == "OnMount" {
		return errFault
	}
	v.joined <- v.PID()
	return nil
}

func (v *visitor) OnParams(lv bennu.Ctx, _ bennu.Params) error {
	if lv.Connected() && v.fault == "OnParams" {
		return errFault
	}
	return nil
}

// OnUnmount waits a little before its call, so a Stop that does not wait ends the tally first.
func (v *visitor) OnUnmount(lv bennu.Ctx) {
	if lv.Connected() {
		time.Sleep(20 * time.Millisecond)
	}
	_, err := v.tally.Add(lv, 1)
	v.book.add(fmt.Sprintf("OnUnmount connected=%v err=%v", lv.Connected(), err))
	if lv.Connected() && v.fault == "OnUnmount" {
		panic(errFault)
	}
}

func (v *visitor) Fail(bennu.Ctx) error { return errFault }

func (v *visitor) Panic(bennu.Ctx) { panic(errFault) }

func renderVisitor(lv bennu.Ctx, v *visitor) (*tree.Tree, error) {
	if lv.Connected() && v.fault == "render" {
		return nil, errFault
	}
	return tree.New([]string{"<p>visitor</p>"}), nil
}

// visit loads and joins a visitor with the fault, and returns its app, book, socket, topic and PID channel.
// It fails the test unless the HTTP request made one call of OnUnmount, and then empties the book.
func visit(t *testing.T, fault string) (app bennu.App, book *guestbook, conn *websocket.Conn, topic string, joined <-chan bennu.PID) {
	t.Helper()
	app, book = newApp(t), new(guestbook)
	tally, pids := tallyIn(t, app), make(chan bennu.PID, 1)
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/visitor", renderVisitor, func() (*visitor, error) {
		return &visitor{Actor: bennu.Actor{}, book: book, tally: tally, fault: fault, joined: pids}, nil
	}))
	mux.Handle(app.Socket())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	_, body := get(t, srv.URL+"/visitor")
	if got, want := book.take(), []string{"OnUnmount connected=false err=<nil>"}; !slices.Equal(got, want) {
		t.Fatalf("the HTTP request gave the calls %v; want %v", got, want)
	}
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/live/websocket?vsn=2.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	topic = "lv:" + match(t, `id="(phx-[^"]+)" data-phx-main`, []byte(body))
	session := match(t, `data-phx-main data-phx-session="([^"]+)"`, []byte(body))
	send(t, conn, fmt.Sprintf(`["1","1",%q,"phx_join",{"session":%q,"url":%q}]`, topic, session, srv.URL+"/visitor"))
	if _, _, err := conn.ReadMessage(); err != nil {
		t.Fatalf("the join got no reply: %v", err)
	}
	return app, book, conn, topic, pids
}

const unmounted = "OnUnmount connected=true err=<nil>"

func TestApp_Handler_callsOnUnmountOnceAtViewEnd(t *testing.T) {
	cast := func(method string) func(*testing.T, bennu.App, *websocket.Conn, string, bennu.PID) {
		return func(t *testing.T, app bennu.App, _ *websocket.Conn, _ string, view bennu.PID) {
			t.Helper()
			if err := livegen.Cast(app.Ctx(t.Context()), livegen.NewActorAddress[visitor](view, ""), method); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, c := range []struct {
		name  string
		fault string
		end   func(t *testing.T, app bennu.App, conn *websocket.Conn, topic string, view bennu.PID)
	}{
		{"closed socket", "", func(_ *testing.T, _ bennu.App, conn *websocket.Conn, _ string, _ bennu.PID) { _ = conn.Close() }},
		{"left view", "", func(t *testing.T, _ bennu.App, conn *websocket.Conn, topic string, _ bennu.PID) {
			t.Helper()
			send(t, conn, fmt.Sprintf(`["1","2",%q,"phx_leave",{}]`, topic))
		}},
		{"handler's error", "", cast("Fail")},
		{"handler's panic", "", cast("Panic")},
		{"OnParams' error", "OnParams", func(*testing.T, bennu.App, *websocket.Conn, string, bennu.PID) {}},
		{"render's error", "render", func(*testing.T, bennu.App, *websocket.Conn, string, bennu.PID) {}},
		{"own panic", "OnUnmount", cast("Fail")},
	} {
		t.Run(c.name, func(t *testing.T) {
			app, book, conn, topic, joined := visit(t, c.fault)
			c.end(t, app, conn, topic, <-joined)
			test.AssertEventually(t, func() bool { return len(book.read()) > 0 }, "a call of OnUnmount")
			if err := app.Stop(); err != nil {
				t.Fatal(err)
			}
			if got := book.read(); !slices.Equal(got, []string{unmounted}) {
				t.Fatalf("the view's end gave the calls %v; want %q once", got, unmounted)
			}
		})
	}
}

func TestApp_Handler_skipsOnUnmountAfterFailedOnMount(t *testing.T) {
	app, book, _, _, _ := visit(t, "OnMount")
	if err := app.Stop(); err != nil {
		t.Fatal(err)
	}
	if got := book.read(); len(got) != 0 {
		t.Fatalf("a failed OnMount gave the calls %v; want none", got)
	}
}

func TestApp_Stop_waitsForOnUnmount(t *testing.T) {
	app, book, _, _, _ := visit(t, "")
	if err := app.Stop(); err != nil {
		t.Fatal(err)
	}
	if got := book.read(); !slices.Equal(got, []string{unmounted}) {
		t.Fatalf("Stop returned after the calls %v; want %q, which reaches the tally", got, unmounted)
	}
}
