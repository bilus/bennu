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
)

// team is a view whose OnMount reads the path and whose OnParams reads the query.
type team struct{ name, page, mounts string }

func (v *team) OnMount(_ bennu.Ctx, p bennu.Params) error {
	v.name = p.PathValue("name")
	v.mounts += "x"
	return nil
}

func (v *team) OnParams(_ bennu.Ctx, p bennu.Params) error {
	v.page = fmt.Sprintf("%s of %s for %s", p.URL.RequestURI(), p.PathValue("name"), p.Session("user"))
	return nil
}

func renderTeam(_ bennu.Ctx, v *team) (*tree.Tree, error) {
	t := tree.New([]string{"<p>", "</p>"})
	t.Set(0, tree.Text(v.page+" mounts="+v.mounts))
	return t, nil
}

func TestApp_Handler_livePatch(t *testing.T) {
	for _, c := range []struct{ name, url, event, want string }{
		{"new query", "http://example.com/teams/red?page=2", "phx_reply", `"/teams/red?page=2 of red for ann mounts=x"`},
		{"no query", "http://example.com/teams/red", "phx_reply", `"/teams/red of red for ann mounts=x"`},
		{"same query", "http://example.com/teams/red?page=1", "phx_reply", `"diff":{}`},
		{"another path of the route", "http://example.com/teams/blue?page=2#top", "phx_reply", `"/teams/blue?page=2 of blue for ann mounts=x"`},
		{"more specific route", "http://example.com/teams/new", "phx_reply", `"response":{"link_redirect":true}`},
		{"no route", "http://example.com/other", "phx_reply", `"response":{"link_redirect":true}`},
		{"escaped slash in the path", "http://example.com/teams%2Fred", "phx_reply", `"response":{"link_redirect":true}`},
		{"malformed URL", "http://example.com/%zz", "phx_error", ``},
	} {
		t.Run(c.name, func(t *testing.T) {
			app := newApp(t)
			mux := http.NewServeMux()
			mux.Handle(app.Handler("/teams/{name}", renderTeam, func() (*team, error) { return new(team), nil },
				bennu.WithSession(func(*http.Request) (map[string]string, error) { return map[string]string{"user": "ann"}, nil })))
			mux.Handle(app.Handler("/teams/new", renderTeam, func() (*team, error) { return new(team), nil }))
			mux.Handle(app.Socket())
			srv := httptest.NewServer(mux)
			defer srv.Close()

			_, body := get(t, srv.URL+"/teams/red?page=1")
			conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/live/websocket?vsn=2.0.0", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			topic := "lv:" + match(t, `id="(phx-[^"]+)" data-phx-main`, []byte(body))
			session := match(t, `data-phx-main data-phx-session="([^"]+)"`, []byte(body))
			send(t, conn, fmt.Sprintf(`["1","1",%q,"phx_join",{"session":%q,"url":%q}]`, topic, session, srv.URL+"/teams/red?page=1"))
			if _, _, err := conn.ReadMessage(); err != nil {
				t.Fatal(err)
			}
			send(t, conn, fmt.Sprintf(`["1","2",%q,"live_patch",{"url":%q}]`, topic, c.url))
			_, reply, err := conn.ReadMessage()
			if err != nil {
				t.Fatal(err)
			}
			if got := string(reply); !strings.Contains(got, c.event) || !strings.Contains(got, c.want) {
				t.Fatalf("the patch got %s; want %s with %s", got, c.event, c.want)
			}
		})
	}
}
