package generator2_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/bilus/bennu/internal/generator2"
	testgen "github.com/bilus/bennu/internal/test/gen"
)

// TestGenerate runs the cases of every YAML file in testdata, one subtest
// per file. The cases of a file run in parallel.
func TestGenerate(t *testing.T) {
	files, err := filepath.Glob("testdata/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("testdata holds no YAML file")
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".yaml"), func(t *testing.T) {
			// 4 parallel cases take less time than the default of 15.
			testgen.RunFile(t, func(dir string) error { return generator2.Generate(dir, generator2.WithCWD(dir)) }, file, testgen.Parallel(4))
		})
	}
}

// selective is a module with a static page and a page that generator2
// cannot generate.
var selective = map[string]string{
	"state.go":      "package main\n\ntype Counter struct{ N int }\n",
	"hello.templ":   "package main\n\nimport \"github.com/bilus/bennu\"\n\ntempl hello(lv bennu.Ctx) {\n\t<h1>Hi</h1>\n}\n",
	"counter.templ": "package main\n\nimport \"github.com/bilus/bennu\"\n\ntempl counter(lv bennu.Ctx, c *Counter) {\n\tif c.N > 0 {\n\t\t<p>positive</p>\n\t}\n}\n",
}

func TestGenerateFiles(t *testing.T) {
	dir := testgen.WriteModule(t, "generate.test", selective)
	if err := generator2.Generate(dir); err == nil {
		t.Fatal("Generate accepts counter.templ, so the module proves nothing about a choice of files")
	}
	if err := generator2.GenerateFiles(dir, []string{filepath.Join(dir, "hello.templ")}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"hello_templ.go":   true,
		"hello_live.go":    true,
		"counter_templ.go": false,
		"counter_live.go":  false,
	} {
		_, err := os.Stat(filepath.Join(dir, name))
		if got := err == nil; got != want {
			t.Errorf("the file %s exists: %v, want %v", name, got, want)
		}
	}
}

func TestGenerateFiles_UnknownFile(t *testing.T) {
	dir := testgen.WriteModule(t, "generate.test", selective)
	t.Chdir(dir)
	err := generator2.GenerateFiles(".", []string{"hello.templ", "missing.templ"})
	if want := "missing.templ: no templ file of this name under ."; err == nil || err.Error() != want {
		t.Errorf("got the error %v, want %s", err, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "hello_templ.go")); err == nil {
		t.Error("the failed run wrote hello_templ.go")
	}
}

func TestGenerateFiles_RelativePaths(t *testing.T) {
	dir := testgen.WriteModule(t, "generate.test", selective)
	t.Chdir(dir)
	if err := generator2.GenerateFiles(".", []string{"hello.templ"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "hello_live.go")); err != nil {
		t.Error(err)
	}
}

func TestGenerate_RelativeDir(t *testing.T) {
	dir := testgen.WriteModule(t, "generate.test", map[string]string{"hello.templ": selective["hello.templ"]})
	t.Chdir(dir)
	if err := generator2.Generate("."); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "hello_live.go")); err != nil {
		t.Error(err)
	}
}

// mistaken is a module whose package app has a mistake in page.templ.
var mistaken = map[string]string{
	"app/state.go":   "package app\n\ntype Counter struct{ Count int }\n",
	"app/page.templ": "package app\n\nimport \"github.com/bilus/bennu\"\n\ntempl page(lv bennu.Ctx, c *Counter) {\n\t<p>{ c.Missing }</p>\n}\n",
}

// mistake is the error of mistaken's page.templ, relative to the module.
const mistake = "app/page.templ:6:9: c.Missing undefined (type *Counter has no field or method Missing)"

func TestGenerate_ErrorRelativeToCwd(t *testing.T) {
	dir := testgen.WriteModule(t, "generate.test", mistaken)
	t.Chdir(dir)
	if err := generator2.Generate("app"); err == nil || err.Error() != mistake {
		t.Errorf("got the error %v, want %s", err, mistake)
	}
}

func TestGenerate_WithCWD(t *testing.T) {
	// The test's own working directory holds no app, so the option alone
	// tells Generate where app stands.
	t.Run("a module without a mistake", func(t *testing.T) {
		dir := testgen.WriteModule(t, "generate.test", map[string]string{
			"app/hello.templ": "package app\n\nimport \"github.com/bilus/bennu\"\n\ntempl hello(lv bennu.Ctx) {\n\t<h1>Hi</h1>\n}\n",
		})
		if err := generator2.Generate("app", generator2.WithCWD(dir)); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "app", "hello_live.go")); err != nil {
			t.Error(err)
		}
	})
	t.Run("a mistake", func(t *testing.T) {
		dir := testgen.WriteModule(t, "generate.test", mistaken)
		if err := generator2.Generate("app", generator2.WithCWD(dir)); err == nil || err.Error() != mistake {
			t.Errorf("got the error %v, want %s", err, mistake)
		}
	})
}

func TestGenerate_WithCWDRelative(t *testing.T) {
	err := generator2.Generate(".", generator2.WithCWD("mod"))
	if want := "the working directory mod is not absolute"; err == nil || err.Error() != want {
		t.Errorf("got the error %v, want %s", err, want)
	}
}

func TestGenerate_concurrentCalls(t *testing.T) {
	files := map[string]string{
		"state.go":   "package main\n\nimport \"github.com/bilus/bennu\"\n\ntype Counter struct{ Count int }\n\nfunc (c *Counter) Inc(lv bennu.Ctx) { c.Count++ }\n",
		"page.templ": "package main\n\nimport \"github.com/bilus/bennu\"\n\ntempl page(lv bennu.Ctx, c *Counter) {\n\t<p>{ c.Count }</p>\n\t<button phx-click={ c.Inc }>+</button>\n}\n",
	}
	generated := func(dir string) string {
		var text strings.Builder
		for _, name := range []string{"page_templ.go", "page_live.go"} {
			file, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // The test wrote the directory.
			if err != nil {
				t.Error(err)
			}
			text.Write(file)
		}
		// A line directive names the module's own directory.
		return strings.ReplaceAll(text.String(), dir, "")
	}
	serial := testgen.WriteModule(t, "generate.test", files)
	if err := generator2.Generate(serial, generator2.WithCWD(serial)); err != nil {
		t.Fatal(err)
	}
	want := generated(serial)

	const calls = 16
	dirs := make([]string, calls)
	errs := make([]error, calls)
	var wg sync.WaitGroup
	for i := range calls {
		dirs[i] = testgen.WriteModule(t, "generate.test", files)
		wg.Go(func() { errs[i] = generator2.Generate(dirs[i], generator2.WithCWD(dirs[i])) })
	}
	wg.Wait()
	for i, dir := range dirs {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if got := generated(dir); got != want {
			t.Errorf("call %d generated\n%s\nwant\n%s", i, got, want)
		}
	}
}
