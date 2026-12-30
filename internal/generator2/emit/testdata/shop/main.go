package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bilus/bennu"

	"emit.test/shop"
)

func main() {
	app, err := bennu.NewApp()
	if err != nil {
		panic(err)
	}
	lv := app.Ctx(context.Background())
	pid, err := bennu.Spawn(lv, shop.NewCart)
	if err != nil {
		panic(err)
	}
	cart := shop.CartRef{PID: pid}
	fmt.Println(cart.Add(lv, "tea", 2))
	// A node gets a new name in each run, so the program prints n in its place.
	fmt.Println(strings.ReplaceAll(fmt.Sprint(cart.Check(lv)), pid.Node, "n"))
	fmt.Println(cart.Clear(lv))
	fmt.Println(cart.Add(lv, "milk", 1))
	fmt.Println(cart.Hold(lv, time.Second, 1))
	fmt.Println(cart.Tag(lv, "gift"))
	fmt.Println(cart.Wait(lv, "late", 3))
	fmt.Println(cart.Audit(lv), shop.IdleRef{PID: bennu.PID{Node: "n", ID: 7}}.PID)
	fmt.Println(cart.Later(lv, time.Second))
	fmt.Println(cart.CastClear(lv))
	fmt.Println(cart.Add(lv, "rice", 1))
	// A cart that does not run has the zero Ref.
	idle, err := shop.NewCart()
	var _ interface{ RefersTo(*shop.Cart) } = idle.Ref()
	fmt.Println(idle.Ref() == shop.CartRef{}, err)
	news := shop.NewsTopic{Name: "front"}
	fmt.Println(news.Subscribe(lv, nil))
	fmt.Println(news.Added(lv, "tea", 2))
}
