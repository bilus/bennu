package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/bilus/bennu/internal/gentest"
)

const shopPage = `package shop

import "github.com/bilus/bennu"

templ page(lv bennu.Ctx) {
	<h1>Shop</h1>
}
`

const shopCart = `package shop

import "github.com/bilus/bennu"

type Cart struct {
	bennu.Actor
}

func (c *Cart) Clear(bennu.Ctx) {}
`

// run runs the bennu command of this checkout in the module with one path.
func run(t *testing.T, dir, path string) {
	t.Helper()
	cmd := exec.Command("go", "run", "-mod=mod", "github.com/bilus/bennu/cmd/bennu", path) //nolint:gosec // The path is a constant of the tests.
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bennu %s ended with %v:\n%s", path, err, out)
	}
}

// has reports whether the module has the file.
func has(t *testing.T, dir, name string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}

func TestBennuWritesOneTemplateForAFileAndTheProxiesTooForADirectory(t *testing.T) {
	dir := gentest.WriteModule(t, "bennu.test", map[string]string{"shop/page.templ": shopPage, "shop/cart.go": shopCart})
	run(t, dir, "shop/page.templ")
	if !has(t, dir, "shop/page_templ.go") || has(t, dir, "shop/cart_proxy.go") {
		t.Fatalf("after bennu shop/page.templ: page_templ.go exists: %t, cart_proxy.go exists: %t; want true and false",
			has(t, dir, "shop/page_templ.go"), has(t, dir, "shop/cart_proxy.go"))
	}
	run(t, dir, ".")
	if !has(t, dir, "shop/cart_proxy.go") {
		t.Fatal("after bennu . the module lacks shop/cart_proxy.go")
	}
}
