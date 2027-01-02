package bennu_test

import (
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestLiveSession_Handler(t *testing.T) {
	for _, c := range []struct{ name, url, want, warning string }{
		{"view of the same group", "/audit/may", `"/audit/may of may for  mounts=x"`, ""},
		{"view of another group", "/reports/may?token=x", `"reason":"unauthorized"`,
			`WARN a link to a view of another group loads the page over HTTP from=/admin/{name} to="/reports/may?token=[redacted]"`},
		{"view without a group", "/teams/red", `"reason":"unauthorized"`,
			"WARN a link to a view of another group loads the page over HTTP from=/admin/{name} to=/teams/red"},
		{"no view", "/about", `"reason":"unauthorized"`,
			"WARN a link to a URL without a view loads the page over HTTP from=/admin/{name} to=/about"},
	} {
		t.Run(c.name, func(t *testing.T) {
			app := newApp(t)
			mux := http.NewServeMux()
			newTeam := func() (*team, error) { return new(team), nil }
			admin := app.LiveSession("admin")
			mux.Handle(admin.Handler("/admin/{name}", renderTeam, newTeam))
			mux.Handle(admin.Handler("/audit/{name}", renderTeam, newTeam))
			mux.Handle(app.LiveSession("reports").Handler("/reports/{name}", renderTeam, newTeam))
			mux.Handle(app.Handler("/teams/{name}", renderTeam, newTeam))
			mux.Handle(app.Socket())
			srv := httptest.NewServer(mux)
			defer srv.Close()

			_, body := get(t, srv.URL+"/admin/log")
			conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/live/websocket?vsn=2.0.0", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			topic := "lv:" + match(t, `id="(phx-[^"]+)" data-phx-main`, []byte(body))
			session := match(t, `data-phx-main data-phx-session="([^"]+)"`, []byte(body))
			var logged strings.Builder
			former := log.Writer()
			log.SetOutput(&logged)
			defer log.SetOutput(former)
			send(t, conn, fmt.Sprintf(`["1","1",%q,"phx_join",{"session":%q,"redirect":%q}]`, topic, session, srv.URL+c.url))
			_, reply, err := conn.ReadMessage()
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(reply), c.want) {
				t.Fatalf("the join got %s; want %s", reply, c.want)
			}
			log.SetOutput(former)
			if got := logged.String(); !strings.Contains(got, c.warning) || c.warning == "" && got != "" {
				t.Errorf("the join logged %q; want %q", got, c.warning)
			}
		})
	}
}
