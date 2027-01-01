//go:build !go1.27

package bennu_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/bilus/bennu"
	testcases "github.com/bilus/bennu/internal/test/cases"
	"github.com/bilus/bennu/internal/tree"
)

type state struct{}
type other struct{}

func page(bennu.Ctx, *state) (*tree.Tree, error) { return tree.New([]string{""}), nil }
func factory() (*state, error)                   { return &state{}, nil }

// TestApp_Handler_argumentShapes checks which arguments Handler accepts and
// which argument its panic names.
func TestApp_Handler_argumentShapes(t *testing.T) {
	type pair struct{ page, factory any }
	// pairs holds the page and the factory of each test case, by its name.
	pairs := map[string]pair{
		"matching pair":                {page, factory},
		"page is not a func":           {"nope", factory},
		"page takes a value":           {func(bennu.Ctx, state) (*tree.Tree, error) { return nil, nil }, factory},
		"page takes no Ctx":            {func(*state) (*tree.Tree, error) { return nil, nil }, factory},
		"page returns nothing":         {func(bennu.Ctx, *state) {}, factory},
		"page omits the error":         {func(bennu.Ctx, *state) *tree.Tree { return nil }, factory},
		"factory is not a func":        {page, 42},
		"factory takes an argument":    {page, func(bennu.Params) (*state, error) { return nil, nil }},
		"factory returns another type": {page, func() (*other, error) { return nil, nil }},
		"factory omits the error":      {page, func() *state { return nil }},
	}
	type testCase struct{ Name, Blames string }
	for _, c := range testcases.Read[testCase](t, "testdata/testcases/handler-shapes.yaml") {
		t.Run(c.Name, func(t *testing.T) {
			p, ok := pairs[c.Name]
			if !ok {
				t.Fatalf("no page and factory for %q", c.Name)
			}
			defer func() {
				r := recover()
				if got, want := r != nil, c.Blames != ""; got != want {
					t.Fatalf("panics = %v, want %v", got, want)
				}
				if c.Blames != "" && !strings.Contains(fmt.Sprint(r), c.Blames+" must be") {
					t.Fatalf("panic %v, want it to blame %s", r, c.Blames)
				}
			}()
			newApp(t).Handler("/probe", p.page, p.factory)
		})
	}
}
