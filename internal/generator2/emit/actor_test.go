package emit_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/bilus/bennu/internal/generator2/emit"
	"github.com/bilus/bennu/internal/generator2/info"
	"github.com/bilus/bennu/internal/gentest"
)

const shopCart = `package shop

import (
	"fmt"
	"time"

	"github.com/bilus/bennu"
)

type Cart struct {
	bennu.Actor

	items int
}

func NewCart(bennu.Ctx, string) (*Cart, error) { return &Cart{}, nil }

func (c *Cart) Add(lv bennu.Ctx, item string, n int) (int, error) {
	c.items += n
	return c.items, nil
}

func (c *Cart) Check(bennu.Ctx) error { return fmt.Errorf("the cart %s holds %d items", c.Key(), c.items) }

func (c *Cart) Clear(_ bennu.Ctx) { c.items = 0 }

func (c *Cart) Hold(bennu.Ctx, time.Duration, int) (time.Duration, error) { return time.Minute, nil }

func (c *Cart) Tag(lv bennu.Ctx, ref string) (string, error) { return "tag " + ref, nil }
`

const shopMain = `package main

import (
	"context"
	"fmt"
	"time"

	"github.com/bilus/bennu"

	"emit.test/shop"
)

func main() {
	app := bennu.NewApp()
	bennu.RegisterActor(&app, shop.NewCart)
	lv := app.Ctx(context.Background())
	cart := shop.CartRef{Key: "c1"}
	fmt.Println(cart.Add(lv, "tea", 2))
	fmt.Println(cart.Check(lv))
	fmt.Println(cart.Clear(lv))
	fmt.Println(cart.Add(lv, "milk", 1))
	fmt.Println(cart.Hold(lv, time.Second, 1))
	fmt.Println(cart.Tag(lv, "gift"))
}
`

func TestAProgramReachesEachKindOfHandlerThroughTheEmittedRef(t *testing.T) {
	dir := gentest.WriteModule(t, "emit.test", map[string]string{"shop/cart.go": shopCart, "main.go": shopMain})
	actors, err := info.LoadActors(filepath.Join(dir, "shop"))
	if err != nil {
		t.Fatal(err)
	}
	outs, err := emit.Proxies(actors)
	if err != nil {
		t.Fatal(err)
	}
	if len(outs) != 1 || outs[0].Path() != filepath.Join(dir, "shop", "cart_proxy.go") {
		t.Fatalf("Proxies returned %d files; want shop/cart_proxy.go alone", len(outs))
	}
	if err := os.WriteFile(outs[0].Path(), outs[0].Text(), 0o600); err != nil {
		t.Fatal(err)
	}
	run := exec.Command("go", "run", "-mod=mod", ".")
	run.Dir = dir
	got, err := run.CombinedOutput()
	const want = "2 <nil>\nnative: call Check on emit.test/shop.Cart/c1: the cart c1 holds 2 items\n<nil>\n1 <nil>\n1m0s <nil>\ntag gift <nil>\n"
	if err != nil || string(got) != want {
		t.Fatalf("the program ended with %v and printed\n%s\nwant\n%s\nwith the proxy file\n%s", err, got, want, outs[0].Text())
	}
}
