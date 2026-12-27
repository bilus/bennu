package main

import (
	"context"
	"fmt"
	"time"

	"github.com/bilus/bennu"

	"emit.test/shop"
)

func main() {
	app := bennu.NewApp()
	lv := app.Ctx(context.Background())
	pid, err := bennu.Spawn(lv, shop.NewCart)
	if err != nil {
		panic(err)
	}
	cart := shop.CartRef{PID: pid}
	fmt.Println(cart.Add(lv, "tea", 2))
	fmt.Println(cart.Check(lv))
	fmt.Println(cart.Clear(lv))
	fmt.Println(cart.Add(lv, "milk", 1))
	fmt.Println(cart.Hold(lv, time.Second, 1))
	fmt.Println(cart.Tag(lv, "gift"))
	fmt.Println(cart.Wait(lv, "late", 3))
	fmt.Println(cart.Audit(lv), shop.IdleRef{PID: 7}.PID)
	fmt.Println(cart.Later(lv, time.Second))
	news := shop.NewsTopic{Name: "front"}
	fmt.Println(news.Subscribe(lv, nil))
	fmt.Println(news.Added(lv, "tea", 2))
}
