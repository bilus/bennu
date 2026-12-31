package native_test

import (
	"context"
	"testing"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
)

const (
	crowdActors = 10_000
	crowdViews  = 500
)

// tally is the actor of the benchmarks; its handlers do no work besides the sum.
type tally struct {
	actor.Actor

	sum int
}

func (t *tally) Add(_ livectx.Ctx, n int) (int, error) {
	t.sum += n
	return t.sum, nil
}

func (t *tally) Note(_ livectx.Ctx, n int) { t.sum += n }

// crowd fills the system with crowdViews views and crowdActors tallies and returns the tallies' PIDs.
func crowd(b *testing.B, sys *native.ActorSystem) []actorsys.PID {
	b.Helper()
	spec, err := actor.NewSpec[livectx.Ctx](func() (*tally, error) { return &tally{Actor: actor.Actor{}, sum: 0}, nil })
	if err != nil {
		b.Fatal(err)
	}
	for range crowdViews {
		sys.RegisterView(new(listener))
	}
	tallies := make([]actorsys.PID, 0, crowdActors)
	for range crowdActors {
		pid, err := sys.Spawn(spec)
		if err != nil {
			b.Fatal(err)
		}
		tallies = append(tallies, pid)
	}
	return tallies
}

func BenchmarkActorSystem_Call_local(b *testing.B) {
	sys := native.NewActorSystem()
	tallies := crowd(b, sys)
	add := actorsys.Message{Name: "Add", Args: []any{1}}
	for i := 0; b.Loop(); i++ {
		if _, err := sys.Call(b.Context(), tallies[i%len(tallies)], add); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkActorSystem_Call_localFromManyCallers(b *testing.B) {
	sys := native.NewActorSystem()
	tallies := crowd(b, sys)
	add := actorsys.Message{Name: "Add", Args: []any{1}}
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		// Each page has its own context; callers that share one wait for each other on its Done channel.
		ctx, cancel := context.WithCancel(b.Context())
		defer cancel()
		for i := 0; pb.Next(); i += 7 {
			if _, err := sys.Call(ctx, tallies[i%len(tallies)], add); err != nil {
				b.Error(err)
				return
			}
		}
	})
}

func BenchmarkActorSystem_Cast_local(b *testing.B) {
	sys := native.NewActorSystem()
	tallies := crowd(b, sys)
	note := actorsys.Message{Name: "Note", Args: []any{1}}
	for i := 0; b.Loop(); i++ {
		if err := sys.Cast(b.Context(), tallies[i%len(tallies)], note); err != nil {
			b.Fatal(err)
		}
	}
}

// NOTE: test.Transport delivers inside Publish, so the remote benchmarks measure the bus's encoding and routing without a network.
func BenchmarkActorSystem_Call_remote(b *testing.B) {
	here, there := twoSystems(b)
	tallies := crowd(b, there)
	for i := 0; b.Loop(); i++ {
		if _, err := here.Call(b.Context(), tallies[i%len(tallies)], add(1)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkActorSystem_Call_remoteFromManyCallers(b *testing.B) {
	here, there := twoSystems(b)
	tallies := crowd(b, there)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for i := 0; pb.Next(); i += 7 {
			if _, err := here.Call(b.Context(), tallies[i%len(tallies)], add(1)); err != nil {
				b.Error(err)
				return
			}
		}
	})
}

func BenchmarkActorSystem_Cast_remote(b *testing.B) {
	here, there := twoSystems(b)
	tallies := crowd(b, there)
	note := actorsys.Message{Name: "Note", Args: []any{1}}
	for i := 0; b.Loop(); i++ {
		if err := here.Cast(b.Context(), tallies[i%len(tallies)], note); err != nil {
			b.Fatal(err)
		}
	}
}
