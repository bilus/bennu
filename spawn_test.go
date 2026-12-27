package bennu_test

import (
	"errors"
	"testing"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/actortest"
)

func TestSpawnStartsAnActorThatHearsItsTopic(t *testing.T) {
	app := bennu.NewApp()
	lv := app.Ctx(t.Context())
	heard := make(chan int, 1)
	pid, err := bennu.Spawn(lv, func() (*actortest.Listener, error) { return actortest.NewListener("t1", heard), nil })
	if err != nil || pid.IsZero() {
		t.Fatalf("Spawn = %v, %v; want a PID", pid, err)
	}
	if reached, err := (actortest.TallyEventsTopic{Name: "t1"}).Added(lv, 5); err != nil || reached != 1 {
		t.Fatalf("Added = %d, %v; want 1, the spawned listener", reached, err)
	}
	if total := <-heard; total != 5 {
		t.Fatalf("the listener heard %d; want 5", total)
	}
}

func TestSpawnReturnsTheFactorysError(t *testing.T) {
	app := bennu.NewApp()
	errNone := errors.New("no listener")
	pid, err := bennu.Spawn(app.Ctx(t.Context()), func() (*actortest.Listener, error) { return nil, errNone })
	if !errors.Is(err, errNone) || !pid.IsZero() {
		t.Fatalf("Spawn = %v, %v; want the zero PID and the factory's error", pid, err)
	}
}
