package livectx_test

import (
	"net/url"
	"testing"

	"github.com/bilus/bennu/internal/livectx"
)

func TestParamsHoldsThePathValuesSessionAndURL(t *testing.T) {
	u, err := url.Parse("http://shop.test/houses/mine/thermostat?unit=c")
	if err != nil {
		t.Fatal(err)
	}
	session := map[string]string{"user": "101"}
	dead := livectx.ParamsOf(livectx.New(t.Context(), "/houses/{house}/thermostat", u, session, false))
	joined := livectx.ParamsOf(livectx.New(t.Context(), "/houses/{house}/thermostat", u, session, true))

	if got := dead.PathValue("house"); got != "mine" {
		t.Errorf("PathValue(house) = %q; want mine", got)
	}
	if got := dead.PathValue("room"); got != "" {
		t.Errorf("PathValue(room) = %q; want the empty string for a wildcard outside the pattern", got)
	}
	if got := dead.Session("user"); got != "101" {
		t.Errorf("Session(user) = %q; want 101", got)
	}
	if got := dead.Session("team"); got != "" {
		t.Errorf("Session(team) = %q; want the empty string for a missing key", got)
	}
	if got := dead.URL.Query().Get("unit"); got != "c" {
		t.Errorf("the URL's unit = %q; want c", got)
	}
	if dead.Connected() || !joined.Connected() {
		t.Errorf("Connected = %v in the dead render and %v at the join; want false and true", dead.Connected(), joined.Connected())
	}
}
