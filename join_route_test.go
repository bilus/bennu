package bennu_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/bilus/bennu"
)

func TestApp_Socket_joinByRoute(t *testing.T) {
	const host = "http://example.com"
	for _, c := range []struct{ name, key, url, want string }{
		{"page's own URL", "url", host + "/teams/red?page=1", `"/teams/red?page=1 of red for ann mounts=x"`},
		{"another query", "url", host + "/teams/red?page=2#top", `"/teams/red?page=2 of red for ann mounts=x"`},
		{"another path of the route", "url", host + "/teams/blue", `"/teams/blue of blue for ann mounts=x"`},
		{"escaped slash in the path value", "url", host + "/teams/red%2Fblue", `"/teams/red%2Fblue of red/blue for ann mounts=x"`},
		{"more specific route", "url", host + "/teams/new", `"reason":"join crashed"`},
		{"no route", "url", host + "/other", `"reason":"join crashed"`},
		{"trailing slash", "url", host + "/teams/red/", `"reason":"join crashed"`},
		{"path with dots", "url", host + "/teams/blue/../red", `"reason":"join crashed"`},
		{"path with two slashes", "url", host + "/teams//red", `"reason":"join crashed"`},
		{"redirect to a path with dots", "redirect", host + "/files/public/../secret", `"reason":"unauthorized"`},
		{"malformed URL", "url", host + "/%zz", `"reason":"join crashed"`},
		{"redirect to the same route", "redirect", host + "/teams/blue", `"/teams/blue of blue for ann mounts=x"`},
		{"redirect to another route", "redirect", host + "/users/bob?page=1", `"/users/bob?page=1 of bob for ann mounts=x"`},
		{"redirect to another group", "redirect", host + "/admin/log", `"status":"error","response":{"reason":"unauthorized"}`},
		{"redirect to no route", "redirect", host + "/other", `"status":"error","response":{"reason":"unauthorized"}`},
		{"malformed redirect", "redirect", host + "/%zz", `"status":"error","response":{"reason":"unauthorized"}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			app := newApp(t)
			mux := http.NewServeMux()
			newTeam := func() (*team, error) { return new(team), nil }
			mux.Handle(app.Handler("/teams/{name}", renderTeam, newTeam,
				bennu.WithSession(func(*http.Request) (map[string]string, error) { return map[string]string{"user": "ann"}, nil })))
			mux.Handle(app.Handler("/teams/new", renderTeam, newTeam))
			mux.Handle(app.Handler("/users/{name}", renderTeam, newTeam))
			mux.Handle(app.Handler("/files/{name...}", renderTeam, newTeam))
			mux.Handle(app.LiveSession("admin").Handler("/admin/{name}", renderTeam, newTeam))
			mux.Handle(app.Socket())
			srv := httptest.NewServer(mux)
			defer srv.Close()

			_, body := get(t, srv.URL+"/teams/red?page=1")
			conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/live/websocket?vsn=2.0.0", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			payload := map[string]string{"session": match(t, `data-phx-main data-phx-session="([^"]+)"`, []byte(body)), c.key: c.url}
			join, err := json.Marshal([]any{"1", "1", "lv:" + match(t, `id="(phx-[^"]+)" data-phx-main`, []byte(body)), "phx_join", payload})
			if err != nil {
				t.Fatal(err)
			}
			send(t, conn, string(join))
			_, reply, err := conn.ReadMessage()
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(reply), c.want) {
				t.Fatalf("the join got %s; want %s", reply, c.want)
			}
		})
	}
}
