package main

import (
	"context"

	"github.com/bilus/bennu"
)

type Wrong struct {
	bennu.Actor
}

func (w *Wrong) Init(lv bennu.Ctx) {}

func main() {
	app, err := bennu.NewApp()
	if err != nil {
		panic(err)
	}
	_, _ = bennu.Spawn(app.Ctx(context.Background()), func() (*Wrong, error) { return new(Wrong), nil })
}
