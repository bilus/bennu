package gen_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/generator"
	testgen "github.com/bilus/bennu/internal/test/gen"
	"github.com/bilus/bennu/internal/transform"
)

// TestRunDrivesACounterAndComparesAnError checks Run on a counter page: a
// click on a method value and a click with a value change the page, and a
// template with a syntax error gives the generator's error.
func TestRunDrivesACounterAndComparesAnError(t *testing.T) {
	counter := `import "github.com/bilus/bennu"

type Counter struct{ Count int }

func (c *Counter) Inc(lv bennu.Ctx) { c.Count++ }

func (c *Counter) Set(lv bennu.Ctx, count int) { c.Count = count }`
	// The old generator names a file by the path it was given, so it runs
	// from the module's directory to name page.templ alone.
	generate := func(path string) error {
		t.Chdir(path)
		return generator.Generate(".", transform.Default()...)
	}
	testgen.Run(t, generate, []testgen.Case{
		{
			Name:  "a method value increments the count",
			State: counter,
			Templ: `import "github.com/bilus/bennu"

templ page(lv bennu.Ctx, c *Counter) {
	<button id="inc" phx-click={ c.Inc }>+</button>
	<button id="seven" phx-click={ c.Set } phx-value-count="7">7</button>
	<p id="n">{ c.Count }</p>
}`,
			New: "&Counter{}",
			Steps: []testgen.Step{
				testgen.Want("#n", "0"),
				testgen.Click("#inc"),
				testgen.Want("#n", "1"),
				testgen.Click("#seven"),
				testgen.Want("#n", "7"),
			},
		},
		{
			Name:  "a string expression without its closing brace",
			State: counter,
			Templ: `import "github.com/bilus/bennu"

templ page(lv bennu.Ctx, c *Counter) {
	<p>{ c.Count </p>
}`,
			Error: "page.templ: string expression: missing close brace: line 6, col 6",
		},
	})
}

// TestRun_SkipsCase checks that Run leaves out a case with a skip reason.
func TestRun_SkipsCase(t *testing.T) {
	generate := func(string) error {
		t.Error("the generator ran for a skipped case")
		return nil
	}
	testgen.Run(t, generate, []testgen.Case{
		{Name: "a template", Templ: "templ view() {}", Plain: "view()", Skip: "the feature is missing"},
		{Name: "a body", Body: "<p>x</p>", Skip: "the feature is missing"},
	})
}

func TestRun_limitsParallelCases(t *testing.T) {
	for _, tt := range []struct{ limit, want int }{{limit: 2, want: 2}, {limit: 0, want: 1}} {
		var mu sync.Mutex
		running, most := 0, 0
		count := func(n int) {
			mu.Lock()
			defer mu.Unlock()
			running += n
			most = max(most, running)
		}
		generate := func(string) error {
			count(1)
			defer count(-1)
			time.Sleep(20 * time.Millisecond)
			return errors.New("stop")
		}
		cases := make([]testgen.Case, 8)
		for i := range cases {
			cases[i] = testgen.Case{Name: fmt.Sprint(i), Error: "stop"}
		}
		t.Run(fmt.Sprint("limit ", tt.limit), func(t *testing.T) {
			testgen.Run(t, generate, cases, testgen.Parallel(tt.limit))
		})
		if most > tt.want {
			t.Errorf("limit %d: %d cases ran at once, want at most %d", tt.limit, most, tt.want)
		}
	}
}
