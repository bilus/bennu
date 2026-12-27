package bennu_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/livegen"
)

// deskNews is the topic of the news page.
type deskNews interface {
	bennu.Topic
	Renamed(lv bennu.Ctx, label string)
}

type newsPage struct {
	bennu.Actor

	label string
}

func mountNewsPage(bennu.Params) (*newsPage, error) {
	return &newsPage{Actor: bennu.Actor{}, label: "old"}, nil
}

func (p *newsPage) Init(lv bennu.Ctx) error { return livegen.Subscribe[deskNews](lv, "front", p) }

func (p *newsPage) Renamed(_ bennu.Ctx, label string) { p.label = label }

func renderNewsPage(_ bennu.Ctx, p *newsPage) (*tree.Tree, error) {
	return tree.New([]string{"<p>label " + p.label + "</p>"}), nil
}

func TestABroadcastRunsTheMethodOnAJoinedPagesStateAndRendersThePage(t *testing.T) {
	app := bennu.NewApp()
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/news", renderNewsPage, mountNewsPage))
	mux.Handle(app.Socket())
	srv := httptest.NewServer(mux)
	defer srv.Close()
	lv := app.Ctx(t.Context())

	_, body := get(t, srv.URL+"/news")
	if reached, err := livegen.Broadcast[deskNews](lv, "front", "Renamed", "early"); reached != 0 || err != nil {
		t.Fatalf("after the HTTP render alone, Broadcast = %d, %v; want 0, since no page has joined", reached, err)
	}

	conn := join(t, srv.URL+"/news", body, "label old")
	if reached, err := livegen.Broadcast[deskNews](lv, "front", "Renamed", "fresh"); reached != 1 || err != nil {
		t.Fatalf("Broadcast = %d, %v; want 1, the joined page", reached, err)
	}
	if reached, err := livegen.Broadcast[deskNews](lv, "back", "Renamed", "other"); reached != 0 || err != nil {
		t.Fatalf("Broadcast on another name = %d, %v; want 0", reached, err)
	}
	if _, update, err := conn.ReadMessage(); err != nil || !strings.Contains(string(update), "label fresh") {
		t.Fatalf("the page's update, read with %v, lacks the new label:\n%s", err, update)
	}
}

// join joins the page whose HTML is body and checks that the reply holds want.
func join(t *testing.T, url, body, want string) *websocket.Conn {
	t.Helper()
	base := url[:strings.LastIndex(url, "/")]
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(base, "http")+"/live/websocket?vsn=2.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	id := match(t, `id="(phx-[^"]+)" data-phx-main`, []byte(body))
	session := match(t, `data-phx-main data-phx-session="([^"]+)"`, []byte(body))
	frame := fmt.Sprintf(`["1","1","lv:%s","phx_join",{"session":%q,"url":%q}]`, id, session, url)
	if err := conn.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
		t.Fatal(err)
	}
	if _, reply, err := conn.ReadMessage(); err != nil || !strings.Contains(string(reply), want) {
		t.Fatalf("the join's reply, read with %v, lacks %q:\n%s", err, want, reply)
	}
	return conn
}
