package main

import (
	"context"

	"github.com/bilus/bennu"
)

type Wrong struct {
	bennu.Actor
}

func (w *Wrong) OnActorNameConflict(lv bennu.Ctx, name string) {}

// WrongRef and Ref stand in for the generated proxy file.
type WrongRef struct {
	PID  bennu.PID
	Name string
}

func (w *Wrong) Ref() WrongRef { return WrongRef{PID: w.PID()} }

func main() {
	app, err := bennu.NewApp()
	if err != nil {
		panic(err)
	}
	_, _, _ = bennu.SpawnNamed(app.Ctx(context.Background()), func() (*Wrong, error) { return new(Wrong), nil }, "wrong")
}
