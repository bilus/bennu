package bennu_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/livegen"
)

// deskPage is a view that reports the PID of its process at each join.
type deskPage struct {
	bennu.Actor

	label  string
	joined chan<- bennu.PID
}

func (p *deskPage) Init(bennu.Ctx) error {
	if !p.PID().IsZero() {
		p.joined <- p.PID()
	}
	return nil
}

func (p *deskPage) Renamed(_ bennu.Ctx, label string) { p.label = label }

func renderDeskPage(_ bennu.Ctx, p *deskPage) (*tree.Tree, error) {
	return tree.New([]string{"<p>label " + p.label + "</p>"}), nil
}

func TestASendToAViewsPIDRunsItsHandlerAndRendersTheView(t *testing.T) {
	app := bennu.NewApp()
	joined := make(chan bennu.PID, 1)
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/desk", renderDeskPage, func(bennu.Params) (*deskPage, error) {
		return &deskPage{Actor: bennu.Actor{}, label: "old", joined: joined}, nil
	}))
	mux.Handle(app.Socket())
	srv := httptest.NewServer(mux)
	defer srv.Close()
	lv := app.Ctx(t.Context())
	_, body := get(t, srv.URL+"/desk")
	conn := join(t, srv.URL+"/desk", body, "label old")
	page := <-joined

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
