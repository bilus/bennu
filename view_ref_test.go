package bennu_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/livegen"
	"github.com/bilus/bennu/test"
)

// deskPage is a view that reports the PID of its process once connected.
type deskPage struct {
	bennu.Actor

	label  string
	joined chan<- bennu.PID
}

func (p *deskPage) OnMount(lv bennu.Ctx, _ bennu.Params) error {
	if lv.Connected() {
		p.joined <- p.PID()
	}
	return nil
}

func (p *deskPage) OnParams(bennu.Ctx, bennu.Params) error { return nil }

func (p *deskPage) OnUnmount(bennu.Ctx) {}

func (p *deskPage) Renamed(_ bennu.Ctx, label string) { p.label = label }

// Wait returns once the page's context ends.
func (p *deskPage) Wait(lv bennu.Ctx) { <-lv.Done() }

// Hang closes started, then returns on release alone, also after the page's end.
func (p *deskPage) Hang(_ bennu.Ctx, started chan<- struct{}, release <-chan struct{}) {
	close(started)
	<-release
}

var errNoLabel = errors.New("no label")

// Rename sets the label and returns the one before; it refuses an empty label and returns the kept one.
func (p *deskPage) Rename(_ bennu.Ctx, label string) (string, error) {
	if label == "" {
		return p.label, errNoLabel
	}
	before := p.label
	p.label = label
	return before, nil
}

func renderDeskPage(_ bennu.Ctx, p *deskPage) (*tree.Tree, error) {
	return tree.New([]string{"<p>label " + p.label + "</p>"}), nil
}

// openDesk serves the desk page in an app with the options, joins it and returns a context, the page's socket and the page's PID.
func openDesk(t *testing.T, options ...bennu.AppOption) (bennu.Ctx, *websocket.Conn, bennu.PID) {
	t.Helper()
	app := newApp(t, options...)
	conn, page := serveDesk(t, app)
	return app.Ctx(t.Context()), conn, page
}

// serveDesk serves the desk page of the app, joins it and returns the page's socket and PID.
func serveDesk(t *testing.T, app bennu.App) (*websocket.Conn, bennu.PID) {
	t.Helper()
	joined := make(chan bennu.PID, 1)
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/desk", renderDeskPage, func() (*deskPage, error) {
		return &deskPage{Actor: bennu.Actor{}, label: "old", joined: joined}, nil
	}))
	mux.Handle(app.Socket())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	_, body := get(t, srv.URL+"/desk")
	conn := join(t, srv.URL+"/desk", body, "label old")
	return conn, <-joined
}

func TestSend_toViewRendersView(t *testing.T) {
	lv, conn, page := openDesk(t)
	desk := livegen.NewActorAddress[deskPage](page, "")

	if err := livegen.Cast(lv, desk, "Renamed", "fresh"); err != nil {
		t.Fatalf("Cast to the view = %v", err)
	}
	if _, update, err := conn.ReadMessage(); err != nil || !strings.Contains(string(update), "label fresh") {
		t.Fatalf("the view's update, read with %v, lacks the new label:\n%s", err, update)
	}

	_ = conn.Close()
	test.AssertEventually(t, func() bool {
		return errors.Is(livegen.Cast(lv, desk, "Renamed", "late"), bennu.ErrNoProcess)
	}, "ErrNoProcess from a cast to the ended view")
}

func TestCall_toViewRendersView(t *testing.T) {
	lv, conn, page := openDesk(t)
	desk := livegen.NewActorAddress[deskPage](page, "")

	if before, err := livegen.Call[string](lv, desk, "Rename", "new"); before != "old" || err != nil {
		t.Fatalf("Rename = %q, %v; want the label before, old", before, err)
	}
	if _, update, err := conn.ReadMessage(); err != nil || !strings.Contains(string(update), "label new") {
		t.Fatalf("the view's update, read with %v, lacks the new label:\n%s", err, update)
	}
	if kept, err := livegen.Call[string](lv, desk, "Rename", ""); kept != "new" || !errors.Is(err, errNoLabel) {
		t.Fatalf("Rename without a label = %q, %v; want the kept label new beside the handler's error", kept, err)
	}
	if before, err := livegen.Call[string](lv, desk, "Rename", "last"); before != "new" || err != nil {
		t.Fatalf("Rename after a refused one = %q, %v; want new, since the view goes on", before, err)
	}

	_ = conn.Close()
	test.AssertEventually(t, func() bool {
		_, err := livegen.Call[string](lv, desk, "Rename", "late")
		return errors.Is(err, bennu.ErrNoProcess)
	}, "ErrNoProcess from a call to the ended view")
}

func TestCall_refusesCallbackOfView(t *testing.T) {
	lv, _, page := openDesk(t)
	desk := livegen.NewActorAddress[deskPage](page, "")
	for method, args := range map[string][]any{
		"OnInit":    nil,
		"OnMount":   {bennu.NewParams("/desk", new(url.URL), nil)},
		"OnParams":  {bennu.NewParams("/desk", new(url.URL), nil)},
		"OnUnmount": nil,
	} {
		if _, err := livegen.Call[any](lv, desk, method, args...); !errors.Is(err, bennu.ErrBadCall) {
			t.Errorf("a call of %s = %v; want ErrBadCall", method, err)
		}
	}
}

func TestKill_refusesView(t *testing.T) {
	lv, conn, page := openDesk(t)
	desk := livegen.NewActorAddress[deskPage](page, "")
	if err := bennu.Kill(lv, page); err == nil || !strings.Contains(err.Error(), "only an actor can be killed") {
		t.Fatalf("Kill of the view = %v; want the error that allows actors alone", err)
	}
	if err := livegen.Cast(lv, desk, "Renamed", "fresh"); err != nil {
		t.Fatalf("Cast to the view after the refused kill = %v", err)
	}
	if _, update, err := conn.ReadMessage(); err != nil || !strings.Contains(string(update), "label fresh") {
		t.Fatalf("the view's update, read with %v, lacks the new label:\n%s", err, update)
	}
}
