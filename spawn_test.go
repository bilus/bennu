package bennu_test

import (
	"errors"
	"testing"

	"github.com/bilus/bennu"
	testactor "github.com/bilus/bennu/internal/test/actor"
)

func TestSpawn_actorHearsTopic(t *testing.T) {
	app := newApp(t)
	lv := app.Ctx(t.Context())
	heard := make(chan int, 1)
	ref, err := bennu.Spawn(lv, func() (*testactor.Listener, error) { return testactor.NewListener("t1", heard), nil })
	if err != nil || ref.PID.IsZero() {
		t.Fatalf("Spawn = %v, %v; want a Ref with a PID", ref, err)
	}
	if err := (testactor.TallyEventsTopic{Name: "t1"}).Added(lv, 5); err != nil {
		t.Fatal(err)
	}
	if total := <-heard; total != 5 {
		t.Fatalf("the listener heard %d; want 5", total)
	}
}

func TestSpawn_factoryError(t *testing.T) {
	app := newApp(t)
	errNone := errors.New("no listener")
	ref, err := bennu.Spawn(app.Ctx(t.Context()), func() (*testactor.Listener, error) { return nil, errNone })
	if !errors.Is(err, errNone) || !ref.PID.IsZero() {
		t.Fatalf("Spawn = %v, %v; want the zero Ref and the factory's error", ref, err)
	}
}
