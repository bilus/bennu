package main

import (
	"context"

	"github.com/bilus/bennu"
)

type Wrong struct {
	bennu.Actor
}

func (w *Wrong) OnActorNameConflict(lv bennu.Ctx, name string) {}

func main() {
	app, err := bennu.NewApp()
	if err != nil {
		panic(err)
	}
	_, _ = bennu.SpawnNamed(app.Ctx(context.Background()), func() (*Wrong, error) { return new(Wrong), nil }, "wrong")
}
