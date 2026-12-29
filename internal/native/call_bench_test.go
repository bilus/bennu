package native_test

import (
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
		for i := 0; pb.Next(); i += 7 {
			if _, err := sys.Call(b.Context(), tallies[i%len(tallies)], add); err != nil {
				b.Error(err)
				return
			}
		}
	})
}

func BenchmarkActorSystem_Send_local(b *testing.B) {
	sys := native.NewActorSystem()
	tallies := crowd(b, sys)
	note := actorsys.Message{Name: "Note", Args: []any{1}}
	for i := 0; b.Loop(); i++ {
		if err := sys.Send(b.Context(), tallies[i%len(tallies)], note); err != nil {
			b.Fatal(err)
		}
	}
}
