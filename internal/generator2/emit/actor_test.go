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

	"emit.test/shop/status"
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

func (c *Cart) Wait(lv bennu.Ctx, err string, time int) (time.Duration, error) { return 0, nil }

func (c *Cart) Audit(bennu.Ctx) status.Err { return nil }
`

// shopCartLater holds a handler of Cart in a second file, which names the import of time explicitly.
const shopCartLater = `package shop

import (
	time "time"

	"github.com/bilus/bennu"
)

func (c *Cart) Later(bennu.Ctx, time.Duration) error { return nil }
`

// shopIdle is an actor without handlers.
const shopIdle = `package shop

import "github.com/bilus/bennu"

type Idle struct {
	bennu.Actor
}
`

const shopStatus = "package status\n\ntype Err = error\n"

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
	fmt.Println(cart.Wait(lv, "late", 3))
	fmt.Println(cart.Audit(lv), shop.IdleRef{Key: "i"}.Key)
	fmt.Println(cart.Later(lv, time.Second))
}
`

func TestAProgramReachesEachKindOfHandlerThroughTheEmittedRef(t *testing.T) {
	dir := gentest.WriteModule(t, "emit.test", map[string]string{
		"shop/cart.go": shopCart, "shop/cart_later.go": shopCartLater, "shop/idle.go": shopIdle, "shop/status/status.go": shopStatus, "main.go": shopMain,
	})
	actors, err := info.LoadActors(filepath.Join(dir, "shop"))
	if err != nil {
		t.Fatal(err)
	}
	outs, err := emit.Proxies(actors)
	if err != nil {
		t.Fatal(err)
	}
	if len(outs) != 2 || outs[0].Path() != filepath.Join(dir, "shop", "cart_proxy.go") || outs[1].Path() != filepath.Join(dir, "shop", "idle_proxy.go") {
		t.Fatalf("Proxies returned %d files; want shop/cart_proxy.go and shop/idle_proxy.go", len(outs))
	}
	for _, o := range outs {
		if err := os.WriteFile(o.Path(), o.Text(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := exec.Command("go", "run", "-mod=mod", ".")
	run.Dir = dir
	got, err := run.CombinedOutput()
	const want = "2 <nil>\nnative: call Check on emit.test/shop.Cart/c1: the cart c1 holds 2 items\n<nil>\n1 <nil>\n1m0s <nil>\ntag gift <nil>\n0s <nil>\n<nil> i\n<nil>\n"
	if err != nil || string(got) != want {
		t.Fatalf("the program ended with %v and printed\n%s\nwant\n%s\nwith the proxy file\n%s", err, got, want, outs[0].Text())
	}
}
