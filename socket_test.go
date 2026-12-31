package bennu_test

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/livegen"
)

const heartbeat = `[null,"9","phoenix","heartbeat",{}]`

func TestApp_Socket_endsSilentConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := openPipedDesk(t)
		time.Sleep(59 * time.Second)
		if err := desk.rename("still here"); err != nil {
			t.Fatalf("a cast to the page after 59 silent seconds = %v", err)
		}
		desk.read(t, "label still here")

		time.Sleep(2 * time.Second)
		if err := desk.rename("late"); !errors.Is(err, bennu.ErrNoProcess) {
			t.Fatalf("a cast to the page after 61 silent seconds = %v; want ErrNoProcess", err)
		}
		// NOTE: The client of a page connects again after an abnormal closure, not after a normal one.
		if _, update, err := desk.conn.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseAbnormalClosure) {
			t.Fatalf("the silent page's socket gave %q, %v; want an abnormal closure", update, err)
		}
	})
}

func TestApp_Socket_keepsConnectionWithHeartbeats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := openPipedDesk(t)
		desk.sendHeartbeats(t, 5)
		if err := desk.rename("fresh"); err != nil {
			t.Fatalf("a cast to the page after 5 minutes of heartbeats = %v", err)
		}
		desk.read(t, "label fresh")
	})
}

func TestApp_Socket_endsConnectionThatTakesNoUpdate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := openPipedDesk(t)
		if err := desk.rename("unread"); err != nil {
			t.Fatal(err)
		}
		// NOTE: The browser goes on sending, but no heartbeat, since its reply would wait for the unread update.
		for range 2 {
			time.Sleep(29 * time.Second)
			send(t, desk.conn, `["1","9","lv:closed","event",{"type":"click","event":"none","value":{}}]`)
		}
		time.Sleep(4 * time.Second)
		if err := desk.rename("late"); !errors.Is(err, bennu.ErrNoProcess) {
			t.Fatalf("a cast to the page whose update stays unread = %v; want ErrNoProcess", err)
		}
	})
}

// pipedDesk is a joined desk page on a connection in memory, so that a test can pass minutes at once.
type pipedDesk struct {
	conn   *websocket.Conn
	rename func(label string) error
	wait   func() error // starts a handler that waits for the page's end
}

// sendHeartbeats passes n minutes, with a heartbeat every 30 seconds.
func (d pipedDesk) sendHeartbeats(t *testing.T, n int) {
	t.Helper()
	for range 2 * n {
		time.Sleep(30 * time.Second)
		send(t, d.conn, heartbeat)
		d.read(t, `"phoenix"`)
	}
}

// read fails the test unless the page's next frame holds want.
func (d pipedDesk) read(t *testing.T, want string) {
	t.Helper()
	if _, frame, err := d.conn.ReadMessage(); err != nil || !strings.Contains(string(frame), want) {
		t.Fatalf("the page's frame, read with %v, lacks %q:\n%s", err, want, frame)
	}
}

// openPipedDesk joins a desk page; call it inside synctest.Test.
func openPipedDesk(t *testing.T, options ...bennu.AppOption) pipedDesk {
	t.Helper()
	const page = "http://desk.test/desk"
	app := newApp(t, options...)
	joined := make(chan bennu.PID, 1)
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/desk", renderDeskPage, func(bennu.Params) (*deskPage, error) {
		return &deskPage{Actor: bennu.Actor{}, label: "old", joined: joined}, nil
	}))
	mux.Handle(app.Socket())

	dead := httptest.NewRecorder()
	mux.ServeHTTP(dead, httptest.NewRequest(http.MethodGet, page, nil))
	id := match(t, `id="(phx-[^"]+)" data-phx-main`, dead.Body.Bytes())
	session := match(t, `data-phx-main data-phx-session="([^"]+)"`, dead.Body.Bytes())

	conns := make(pipeListener, 1)
	go func() { _ = http.Serve(conns, mux) }() //nolint:gosec // no request of a stranger reaches the pipe
	browser, server := net.Pipe()
	conns <- server
	dialer := *websocket.DefaultDialer
	dialer.NetDial = func(string, string) (net.Conn, error) { return browser, nil }
	conn, _, err := dialer.Dial("ws://desk.test/live/websocket?vsn=2.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
		close(conns)
		if err := app.Stop(); err != nil {
			t.Error(err)
		}
	})

	desk := pipedDesk{conn: conn, rename: nil, wait: nil}
	send(t, conn, fmt.Sprintf(`["1","1","lv:%s","phx_join",{"session":%q,"url":%q}]`, id, session, page))
	desk.read(t, "label old")
	address := livegen.NewActorAddress[deskPage](<-joined, "")
	desk.rename = func(label string) error { return livegen.Cast(app.Ctx(t.Context()), address, "Renamed", label) }
	desk.wait = func() error { return livegen.Cast(app.Ctx(t.Context()), address, "Wait") }
	return desk
}

// pipeListener hands the server the connections that a test sends.
type pipeListener chan net.Conn

func (l pipeListener) Accept() (net.Conn, error) {
	conn, open := <-l
	if !open {
		return nil, net.ErrClosed
	}
	return conn, nil
}

func (l pipeListener) Close() error { return nil }

func (l pipeListener) Addr() net.Addr { return &net.UnixAddr{Name: "pipe", Net: "unix"} }
