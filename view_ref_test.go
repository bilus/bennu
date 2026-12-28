package bennu_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/livegen"
)

// deskPage is a view that reports the PID of its process once connected.
type deskPage struct {
	bennu.Actor

	label  string
	joined chan<- bennu.PID
}

func (p *deskPage) Init(lv bennu.Ctx) error {
	if lv.Connected() {
		p.joined <- p.PID()
	}
	return nil
}

func (p *deskPage) Renamed(_ bennu.Ctx, label string) { p.label = label }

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

// openDesk serves the desk page, joins it and returns a context, the page's socket and the page's PID.
func openDesk(t *testing.T) (bennu.Ctx, *websocket.Conn, bennu.PID) {
	t.Helper()
	app := bennu.NewApp()
	joined := make(chan bennu.PID, 1)
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/desk", renderDeskPage, func(bennu.Params) (*deskPage, error) {
		return &deskPage{Actor: bennu.Actor{}, label: "old", joined: joined}, nil
	}))
	mux.Handle(app.Socket())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	_, body := get(t, srv.URL+"/desk")
	conn := join(t, srv.URL+"/desk", body, "label old")
	return app.Ctx(t.Context()), conn, <-joined
}

func TestASendToAViewsPIDRunsItsHandlerAndRendersTheView(t *testing.T) {
	lv, conn, page := openDesk(t)

	if err := livegen.Send(lv, page, "Renamed", "fresh"); err != nil {
		t.Fatalf("Send to the view = %v", err)
	}
	if _, update, err := conn.ReadMessage(); err != nil || !strings.Contains(string(update), "label fresh") {
		t.Fatalf("the view's update, read with %v, lacks the new label:\n%s", err, update)
	}

	_ = conn.Close()
	for range 200 {
		if err := livegen.Send(lv, page, "Renamed", "late"); errors.Is(err, bennu.ErrNoProcess) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("a send to the ended view never returned ErrNoProcess")
}

func TestACallToAViewsPIDReturnsTheHandlersResultAndRendersTheView(t *testing.T) {
	lv, conn, page := openDesk(t)

	if before, err := livegen.Call[string](lv, page, "Rename", "new"); before != "old" || err != nil {
		t.Fatalf("Rename = %q, %v; want the label before, old", before, err)
	}
	if _, update, err := conn.ReadMessage(); err != nil || !strings.Contains(string(update), "label new") {
		t.Fatalf("the view's update, read with %v, lacks the new label:\n%s", err, update)
	}
	if kept, err := livegen.Call[string](lv, page, "Rename", ""); kept != "new" || !errors.Is(err, errNoLabel) {
		t.Fatalf("Rename without a label = %q, %v; want the kept label new beside the handler's error", kept, err)
	}
	if before, err := livegen.Call[string](lv, page, "Rename", "last"); before != "new" || err != nil {
		t.Fatalf("Rename after a refused one = %q, %v; want new, since the view goes on", before, err)
	}

	_ = conn.Close()
	for range 200 {
		if _, err := livegen.Call[string](lv, page, "Rename", "late"); errors.Is(err, bennu.ErrNoProcess) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("a call to the ended view never returned ErrNoProcess")
}
