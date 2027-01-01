package bennu_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/livegen"
)

// visits counts the visits of one page.
type visits struct {
	bennu.Actor

	page string
	n    int
}

// visitsRef and Ref stand in for the generated proxy file.
type visitsRef struct {
	PID  bennu.PID
	Name string
}

func (v *visits) Ref() visitsRef { return visitsRef{PID: v.PID(), Name: ""} }

func spawnVisits(t *testing.T, lv bennu.Ctx, page string) livegen.ActorAddress {
	t.Helper()
	ref, err := bennu.Spawn(lv, func() (*visits, error) { return &visits{Actor: bennu.Actor{}, page: page, n: 0}, nil })
	if err != nil {
		t.Fatal(err)
	}
	return livegen.NewActorAddress[visits](ref.PID, ref.Name)
}

func (v *visits) Next(bennu.Ctx) (string, error) {
	v.n++
	return fmt.Sprintf("%s %d", v.page, v.n), nil
}

func (v *visits) Forget(bennu.Ctx) { v.n = 0 }

func TestSpawn_actorCallableOutsidePage(t *testing.T) {
	app := newApp(t)
	lv := app.Ctx(t.Context())
	home, about := spawnVisits(t, lv, "home"), spawnVisits(t, lv, "about")
	for _, want := range []string{"home 1", "home 2"} {
		if got, err := livegen.Call[string](lv, home, "Next"); got != want || err != nil {
			t.Fatalf("Next = %q, %v; want %q", got, err, want)
		}
	}
	if err := livegen.Cast(lv, home, "Forget"); err != nil {
		t.Fatal(err)
	}
	if got, err := livegen.Call[string](lv, home, "Next"); got != "home 1" || err != nil {
		t.Fatalf("Next after Forget = %q, %v; want home 1", got, err)
	}
	if got, err := livegen.Call[string](lv, about, "Next"); got != "about 1" || err != nil {
		t.Fatalf("Next of another actor = %q, %v; want about 1", got, err)
	}
}

// visitPage shows the visits that its OnMount and its render count on one actor.
type visitPage struct {
	label string
	home  livegen.ActorAddress
}

func (p *visitPage) OnMount(lv bennu.Ctx, _ bennu.Params) error {
	label, err := livegen.Call[string](lv, p.home, "Next")
	p.label = label
	return err
}

func renderVisitPage(lv bennu.Ctx, p *visitPage) (*tree.Tree, error) {
	label, err := livegen.Call[string](lv, p.home, "Next")
	return tree.New([]string{"<p>" + p.label + ", " + label + "</p>"}), err
}

func TestSpawn_actorCallableFromPage(t *testing.T) {
	app := newApp(t)
	home := spawnVisits(t, app.Ctx(t.Context()), "home")
	mount := func(bennu.Params) (*visitPage, error) { return &visitPage{label: "", home: home}, nil }
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/visit", renderVisitPage, mount))
	mux.Handle(app.Socket())
	srv := httptest.NewServer(mux)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/visit")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || !strings.Contains(string(body), "<p>home 1, home 2</p>") {
		t.Fatalf("the HTTP render, read with %v, lacks the visits of its mount and its render:\n%s", err, body)
	}

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/live/websocket?vsn=2.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	id := match(t, `id="(phx-[^"]+)" data-phx-main`, body)
	session := match(t, `data-phx-main data-phx-session="([^"]+)"`, body)
	join := fmt.Sprintf(`["1","1","lv:%s","phx_join",{"session":%q,"url":%q}]`, id, session, srv.URL+"/visit")
	if err := conn.WriteMessage(websocket.TextMessage, []byte(join)); err != nil {
		t.Fatal(err)
	}
	_, reply, err := conn.ReadMessage()
	if err != nil || !strings.Contains(string(reply), "home 3, home 4") {
		t.Fatalf("the join's reply, read with %v, lacks the visits of its mount and its render:\n%s", err, reply)
	}
}
