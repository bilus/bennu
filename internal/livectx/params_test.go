package livectx_test

import (
	"net/url"
	"testing"

	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/livectx"
	testcases "github.com/bilus/bennu/internal/test/cases"
)

// pathCase is a test case of TestParams_PathValue.
type pathCase struct{ Pattern, Path, Name, Want string }

func TestParams_PathValue(t *testing.T) {
	for _, c := range testcases.Read[pathCase](t, "testdata/testcases/path-values.yaml") {
		u := new(url.URL)
		u.Path = c.Path
		p := livectx.NewParams(c.Pattern, u, nil)
		if got := p.PathValue(c.Name); got != c.Want {
			t.Errorf("PathValue(%q) over %q and %q = %q, want %q", c.Name, c.Pattern, c.Path, got, c.Want)
		}
	}
}

func TestParams_Session(t *testing.T) {
	p := livectx.NewParams("/", new(url.URL), map[string]string{"user": "101"})
	if got := p.Session("user"); got != "101" {
		t.Errorf("Session(user) = %q; want 101", got)
	}
	if got := p.Session("team"); got != "" {
		t.Errorf("Session(team) = %q; want the empty string for a missing key", got)
	}
}

func TestParams_LookupCrash(t *testing.T) {
	var report effect.CrashReport
	report.Message = "no database"
	crashed := livectx.NewParams("/", new(url.URL), livectx.CrashSession(report))
	if got, ok, err := crashed.LookupCrash(); err != nil || !ok || got.Message != "no database" {
		t.Errorf("LookupCrash() = %+v, %v, %v; want the report of the session", got, ok, err)
	}
	if got, ok, err := livectx.NewParams("/", new(url.URL), nil).LookupCrash(); err != nil || ok {
		t.Errorf("LookupCrash() without a crash = %+v, %v, %v; want false", got, ok, err)
	}
}
