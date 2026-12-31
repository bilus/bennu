package native_test

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

func TestActorSystem_Stop_waitsForRunningHandler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := native.NewActorSystem()
		s, pid := posted(t, sys)
		if err := sys.Cast(t.Context(), pid, actorsys.Message{Name: "Hold", Args: nil}); err != nil {
			t.Fatal(err)
		}
		<-s.entered
		time.AfterFunc(4*time.Second, func() { close(s.release) })
		if err := sys.Stop(); err != nil || s.held.Load() != 1 {
			t.Fatalf("Stop = %v after %d handlers; want nil after the one that ran", err, s.held.Load())
		}
	})
}

func TestActorSystem_Stop_errorNamesActorThatStillRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := native.NewActorSystem()
		stuck, pid := posted(t, sys)
		posted(t, sys) // an idle actor, which ends at once
		if err := sys.Cast(t.Context(), pid, actorsys.Message{Name: "Hold", Args: nil}); err != nil {
			t.Fatal(err)
		}
		<-stuck.entered
		begin := time.Now()
		err := sys.Stop()
		if err == nil || strings.Count(err.Error(), "still runs") != 1 || !strings.Contains(err.Error(), pid.String()) {
			t.Fatalf("Stop = %v; want an error that names %v alone", err, pid)
		}
		if waited := time.Since(begin); waited != 5*time.Second {
			t.Fatalf("Stop waited %v; want 5s", waited)
		}
		if again := sys.Stop(); again == nil || again.Error() != err.Error() {
			t.Fatalf("the second Stop = %v; want the first one's error", again)
		}
		close(stuck.release)
	})
}

// badUnjoinableRegistry is a registry that no node can join.
type badUnjoinableRegistry struct{ bus.Registry }

var errDeparted = errors.New("the registry is gone")

func (badUnjoinableRegistry) Join(string, func(bus.NameConflict)) (func(), error) { return nil, errDeparted }

// served is a bus that counts the nodes that it serves.
type served struct {
	bus.Bus

	nodes int
}

func (s *served) Serve(string, bus.Receiver) (func(), error) {
	s.nodes++
	return func() { s.nodes-- }, nil
}

func TestNewActorSystemWith_leavesBusWithoutRegistry(t *testing.T) {
	on := &served{Bus: bus.Local(), nodes: 0}
	if _, err := native.NewActorSystemWith(on, badUnjoinableRegistry{Registry: bus.LocalRegistry()}); !errors.Is(err, errDeparted) {
		t.Fatalf("NewActorSystemWith = %v; want the registry's error", err)
	}
	if on.nodes != 0 {
		t.Fatalf("the bus still serves %d nodes; want none after the failure", on.nodes)
	}
}
