package bennu_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/tree"
)

// guestbook records the steps of a guest view's start, in their order.
type guestbook struct {
	mu    sync.Mutex
	steps []string
}

func (b *guestbook) add(step string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.steps = append(b.steps, step)
}

func (b *guestbook) read() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.steps)
}

// take returns the steps and empties the book.
func (b *guestbook) take() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	steps := b.steps
	b.steps = nil
	return steps
}

// guest is a view and an actor whose OnMount greets, or fails when broken, and whose OnParams names the table.
type guest struct {
	bennu.Actor

	book     *guestbook
	broken   bool
	greeting string
}

func (g *guest) OnInit(bennu.Ctx) error {
	g.book.add("init")
	return nil
}

func (g *guest) OnMount(lv bennu.Ctx, p bennu.Params) error {
	if g.broken {
		return errors.New("no guest list")
	}
	g.book.add(fmt.Sprintf("OnMount connected=%v name=%s user=%s table=%s",
		lv.Connected(), p.PathValue("name"), p.Session("user"), p.URL.Query().Get("table")))
	g.greeting = "welcome"
	return nil
}

// OnParams fails for the table "none".
func (g *guest) OnParams(lv bennu.Ctx, p bennu.Params) error {
	table := p.URL.Query().Get("table")
	if table == "none" {
		return errors.New("no such table")
	}
	g.book.add(fmt.Sprintf("OnParams connected=%v name=%s user=%s table=%s", lv.Connected(), p.PathValue("name"), p.Session("user"), table))
	g.greeting += " to table " + table
	return nil
}

func newGuestFactory(book *guestbook, broken bool) func() (*guest, error) {
	return func() (*guest, error) {
		book.add("factory")
		return &guest{Actor: bennu.Actor{}, book: book, broken: broken, greeting: ""}, nil
	}
}

func renderGuest(_ bennu.Ctx, g *guest) (*tree.Tree, error) {
	return tree.New([]string{"<p>greeting " + g.greeting + "</p>"}), nil
}

func TestHandler_onParamsRunsAfterOnMount(t *testing.T) {
	book := new(guestbook)
	app := newApp(t)
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/guests/{name}", renderGuest, newGuestFactory(book, false),
		bennu.WithSession(func(*http.Request) (map[string]string, error) { return map[string]string{"user": "101"}, nil })))
	mux.Handle(app.Socket())
	srv := httptest.NewServer(mux)
	defer srv.Close()

	status, body := get(t, srv.URL+"/guests/ann?table=7")
	if status != http.StatusOK || !strings.Contains(body, "greeting welcome to table 7") {
		t.Fatalf("the dead render answered %d without the greeting:\n%s", status, body)
	}
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/live/websocket?vsn=2.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	id := match(t, `id="(phx-[^"]+)" data-phx-main`, []byte(body))
	session := match(t, `data-phx-main data-phx-session="([^"]+)"`, []byte(body))
	send(t, conn, fmt.Sprintf(`["1","1","lv:%s","phx_join",{"session":%q,"url":%q}]`, id, session, srv.URL+"/guests/ann?table=7"))
	if _, reply, err := conn.ReadMessage(); err != nil || !strings.Contains(string(reply), "greeting welcome to table 7") {
		t.Fatalf("the join's reply, read with %v, lacks the greeting:\n%s", err, reply)
	}

	want := []string{
		"factory", "init", "OnMount connected=false name=ann user=101 table=7", "OnParams connected=false name=ann user=101 table=7",
		"factory", "init", "OnMount connected=true name=ann user=101 table=7", "OnParams connected=true name=ann user=101 table=7",
	}
	if got := book.read(); !slices.Equal(got, want) {
		t.Fatalf("the view started with the steps %v; want %v", got, want)
	}
}

func TestHandler_onMountErrorFailsView(t *testing.T) {
	app := newApp(t)
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/on-mount", renderGuest, newGuestFactory(new(guestbook), true)))
	mux.Handle(app.Handler("/factory", renderGuest, func() (*guest, error) { return nil, errors.New("no guest list") }))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	failedOnMount, _ := get(t, srv.URL+"/on-mount")
	failedFactory, _ := get(t, srv.URL+"/factory")
	if failedOnMount == http.StatusOK || failedOnMount != failedFactory {
		t.Fatalf("a failed OnMount answered %d and a failed factory %d; want the same failure", failedOnMount, failedFactory)
	}
}

func TestHandler_onParamsErrorFailsView(t *testing.T) {
	app := newApp(t)
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/guests", renderGuest, newGuestFactory(new(guestbook), false)))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	if status, _ := get(t, srv.URL+"/guests?table=none"); status != http.StatusInternalServerError {
		t.Fatalf("a failed OnParams answered %d; want 500", status)
	}
}
