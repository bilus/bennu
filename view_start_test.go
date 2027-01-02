package bennu_test

import (
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/devtool"
	"github.com/bilus/bennu/internal/tree"
)

// initWithoutError is an actor whose OnInit has a wrong signature.
type initWithoutError struct{ bennu.Actor }

func (*initWithoutError) OnInit(bennu.Ctx) {}

// mountWithoutParams has an OnMount with a wrong signature.
type mountWithoutParams struct{}

func (*mountWithoutParams) OnMount(bennu.Ctx) error { return nil }

// paramsWithoutError has an OnParams with a wrong signature.
type paramsWithoutError struct{}

func (*paramsWithoutError) OnParams(bennu.Ctx, bennu.Params) {}

// unmountWithError has an OnUnmount with a wrong signature.
type unmountWithError struct{}

func (*unmountWithError) OnUnmount(bennu.Ctx) error { return nil }

// getView returns the status and body of a page whose view has the state T, and the log of the request.
func getView[T any](t *testing.T) (status int, body, logged string) {
	t.Helper()
	app := newApp(t, devtool.Enable())
	mux := http.NewServeMux()
	render := func(bennu.Ctx, *T) (*tree.Tree, error) { return tree.New([]string{"<p>started</p>"}), nil }
	mux.Handle(app.Handler("/view", render, func() (*T, error) { return new(T), nil }))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var lines strings.Builder
	former := log.Writer()
	log.SetOutput(&lines)
	defer log.SetOutput(former)
	status, body = get(t, srv.URL+"/view")
	return status, body, lines.String()
}

func TestApp_Handler_failsRequestsOnWrongSignature(t *testing.T) {
	for _, c := range []struct {
		name string
		get  func(*testing.T) (int, string, string)
		want string
	}{
		{"OnInit", getView[initWithoutError], "*bennu_test.initWithoutError: method OnInit: its signature must be"},
		{"OnMount", getView[mountWithoutParams], "*bennu_test.mountWithoutParams: method OnMount: its signature must be"},
		{"OnParams", getView[paramsWithoutError], "*bennu_test.paramsWithoutError: method OnParams: its signature must be"},
		{"OnUnmount", getView[unmountWithError], "*bennu_test.unmountWithError: method OnUnmount: its signature must be"},
	} {
		t.Run(c.name, func(t *testing.T) {
			status, body, logged := c.get(t)
			if status != http.StatusInternalServerError {
				t.Errorf("the page answered %d; want 500", status)
			}
			if !strings.Contains(logged, c.want) {
				t.Errorf("the log lacks %q:\n%s", c.want, logged)
			}
			if !strings.Contains(body, c.want) {
				t.Errorf("devtools lack %q:\n%s", c.want, body)
			}
		})
	}
}
