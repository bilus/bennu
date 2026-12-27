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

// guest is a view whose Init greets, or fails when broken.
type guest struct {
	book     *guestbook
	broken   bool
	greeting string
}

func (g *guest) Init(lv bennu.Ctx) error {
	if g.broken {
		return errors.New("no guest list")
	}
	g.book.add(fmt.Sprint("init connected=", lv.Connected()))
	g.greeting = "welcome"
	return nil
}

func mountGuest(book *guestbook, broken bool) func(bennu.Params) (*guest, error) {
	return func(bennu.Params) (*guest, error) {
		book.add("mount")
		return &guest{book: book, broken: broken, greeting: ""}, nil
	}
}

func renderGuest(_ bennu.Ctx, g *guest) (*tree.Tree, error) {
	return tree.New([]string{"<p>greeting " + g.greeting + "</p>"}), nil
}

func TestInitRunsAfterMountInTheDeadRenderAndAtTheJoin(t *testing.T) {
	book := new(guestbook)
	app := bennu.NewApp()
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/guest", renderGuest, mountGuest(book, false)))
	mux.Handle(app.Socket())
	srv := httptest.NewServer(mux)
	defer srv.Close()

	status, body := get(t, srv.URL+"/guest")
	if status != http.StatusOK || !strings.Contains(body, "greeting welcome") {
		t.Fatalf("the dead render answered %d without Init's greeting:\n%s", status, body)
	}
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/live/websocket?vsn=2.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	id := match(t, `id="(phx-[^"]+)" data-phx-main`, []byte(body))
	session := match(t, `data-phx-main data-phx-session="([^"]+)"`, []byte(body))
	send(t, conn, fmt.Sprintf(`["1","1","lv:%s","phx_join",{"session":%q,"url":%q}]`, id, session, srv.URL+"/guest"))
	if _, reply, err := conn.ReadMessage(); err != nil || !strings.Contains(string(reply), "greeting welcome") {
		t.Fatalf("the join's reply, read with %v, lacks Init's greeting:\n%s", err, reply)
	}

	want := []string{"mount", "init connected=false", "mount", "init connected=true"}
	if got := book.read(); !slices.Equal(got, want) {
		t.Fatalf("the view started with the steps %v; want %v", got, want)
	}
}

func TestAnInitErrorFailsTheViewAsAMountErrorDoes(t *testing.T) {
	app := bennu.NewApp()
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/init", renderGuest, mountGuest(new(guestbook), true)))
	mux.Handle(app.Handler("/mount", renderGuest, func(bennu.Params) (*guest, error) { return nil, errors.New("no guest list") }))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	failedInit, _ := get(t, srv.URL+"/init")
	failedMount, _ := get(t, srv.URL+"/mount")
	if failedInit == http.StatusOK || failedInit != failedMount {
		t.Fatalf("a failed Init answered %d and a failed mount %d; want the same failure", failedInit, failedMount)
	}
}
