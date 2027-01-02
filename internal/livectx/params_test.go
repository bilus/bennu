package livectx_test

import (
	"net/http"
	"net/http/httptest"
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

func TestParams_PathValue_sameAsServeMux(t *testing.T) {
	for _, c := range []struct{ pattern, url string }{
		{"/teams/{name}", "/teams/red?page=1"},
		{"/teams/{name}", "/teams/red%2Fblue"},
		{"/teams/{name}", "/teams/%2Fred"},
		{"/teams/{name}", "/teams/red%20team"},
		{"/teams/{name}", "/teams/100%2525"},
		{"/teams/{name}/", "/teams/red/"},
		{"/teams/{name}/{$}", "/teams/red/"},
		{"/teams/{name}/users/{id}", "/teams/a%2Fb/users/7"},
		{"/files/{name...}", "/files/a/b"},
		{"/files/{name...}", "/files/a/b/"},
		{"/files/{name...}", "/files/a%2Fb/c"},
		{"/files/{name...}", "/files/"},
		{"example.com/teams/{name}", "/teams/red"},
	} {
		t.Run(c.pattern+" "+c.url, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, c.url, nil)
			matched := false
			mux := http.NewServeMux()
			mux.HandleFunc(c.pattern, func(_ http.ResponseWriter, r *http.Request) {
				matched = true
				p := livectx.NewParams(c.pattern, r.URL, nil)
				for _, key := range []string{"name", "id"} {
					if got, want := p.PathValue(key), r.PathValue(key); got != want {
						t.Errorf("PathValue(%q) is %q; ServeMux has %q", key, got, want)
					}
				}
			})
			mux.ServeHTTP(httptest.NewRecorder(), r)
			if !matched {
				t.Fatal("the pattern did not match")
			}
		})
	}
}
