package native_test

import (
	"context"
	"errors"
	"math/rand/v2"
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

// crowdOfMeters is the systems of a stress run and the meters that still may run.
type crowdOfMeters struct {
	systems []*native.ActorSystem
	spec    actor.Spec

	mu     sync.Mutex
	meters []actorsys.PID
	owners map[string]*native.ActorSystem // the system of each node
}

// owner returns the system that runs the meter.
func (c *crowdOfMeters) owner(pid actorsys.PID) *native.ActorSystem {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.owners[pid.Node]
}

func (c *crowdOfMeters) spawn(sys *native.ActorSystem) error {
	pid, err := sys.Spawn(c.spec)
	if err != nil {
		return err //nolint:wrapcheck // the test reads the error as it is
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.meters = append(c.meters, pid)
	c.owners[pid.Node] = sys
	return nil
}

// pick returns one meter; with remove it also takes the meter out of the crowd.
func (c *crowdOfMeters) pick(r *rand.Rand, remove bool) actorsys.PID {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := r.IntN(len(c.meters))
	pid := c.meters[i]
	if remove && len(c.meters) > 8 {
		c.meters[i] = c.meters[len(c.meters)-1]
		c.meters = c.meters[:len(c.meters)-1]
	}
	return pid
}

// ended reports whether err is the error that a call or cast may return while meters end.
func ended(err error) bool { return errors.Is(err, actorsys.ErrNoProcess) }

func TestActorSystem_stressAcrossThreeSystems(t *testing.T) {
	workers, steps := 16, 2000
	if testing.Short() {
		workers, steps = 8, 200
	}
	before := runtime.NumGoroutine()
	transport := test.NewTransport()
	counts := new(ledger)
	spec, err := actor.NewSpec[livectx.Ctx](func() (*meter, error) {
		return &meter{Actor: actor.Actor{}, ledger: counts, sum: 0}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	crowd := &crowdOfMeters{systems: nil, spec: spec, mu: sync.Mutex{}, meters: nil, owners: map[string]*native.ActorSystem{}}
	for i := range 3 {
		on := transport
		if i > 0 {
			on = transport.Peer()
		}
		crowd.systems = append(crowd.systems, systemOn(t, bus.Network(on)))
		for range 8 {
			if err := crowd.spawn(crowd.systems[i]); err != nil {
				t.Fatal(err)
			}
		}
	}

	var acked, queued, tokens atomic.Int64
	var failures sync.Map // the first unexpected outcome of each kind
	fail := func(kind string, detail any) { failures.LoadOrStore(kind, detail) }
	// A call that never returns would hold up the test, so each one has a limit that no step should reach.
	patient, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			r := rand.New(rand.NewPCG(uint64(w), 7)) //nolint:gosec // a repeatable mix of steps, no secret
			for range steps {
				sys := crowd.systems[r.IntN(len(crowd.systems))]
				switch step := r.IntN(100); {
				case step < 40:
					got, err := sys.Call(patient, crowd.pick(r, false), actorsys.Message{Name: "Add", Args: []any{1}, ResultType: reflect.TypeFor[int]()})
					switch _, isInt := got.(int); {
					case err == nil && isInt:
						acked.Add(1)
					case err == nil:
						fail("Add returned another type", got)
					case !ended(err):
						fail("Add returned another error", err)
					}
				case step < 70:
					token := tokens.Add(1)
					got, err := sys.Call(patient, crowd.pick(r, false), actorsys.Message{Name: "Echo", Args: []any{token}, ResultType: reflect.TypeFor[int64]()})
					if err == nil && got != token {
						fail("Echo returned the reply of another call", []any{got, token})
					}
					if err != nil && !ended(err) {
						fail("Echo returned another error", err)
					}
				case step < 85:
					switch err := sys.Cast(patient, crowd.pick(r, false), actorsys.Message{Name: "Note", Args: nil}); {
					case err == nil:
						queued.Add(1)
					case !ended(err):
						fail("Cast returned another error", err)
					}
				case step < 92:
					if err := sys.Broadcast(ticks, actorsys.Message{Name: "Tick", Args: nil}); err != nil {
						fail("Broadcast returned an error", err)
					}
				case step < 96:
					if err := crowd.spawn(sys); err != nil {
						fail("Spawn returned an error", err)
					}
				case step < 98:
					if _, err := sys.Call(patient, crowd.pick(r, true), actorsys.Message{Name: "Quit", Args: nil}); err != nil && !ended(err) {
						fail("Quit returned another error", err)
					}
				case step < 99:
					// A system kills its own meters alone.
					pid := crowd.pick(r, true)
					if err := crowd.owner(pid).Kill(pid); err != nil && !ended(err) {
						fail("Kill returned another error", err)
					}
				default:
					ctx, cancel := context.WithTimeout(t.Context(), 1)
					_, err := sys.Call(ctx, actorsys.PID{Node: "absent", ID: 1}, actorsys.Message{Name: "Add", Args: []any{1}})
					cancel()
					if !errors.Is(err, context.DeadlineExceeded) {
						fail("a call to an absent node returned another error", err)
					}
				}
			}
		})
	}
	wg.Wait()
	failures.Range(func(kind, detail any) bool {
		t.Errorf("%v: %v", kind, detail)
		return true
	})
	if acked.Load() != counts.added.Load() {
		t.Errorf("%d Add calls returned a total, and %d Add handlers ran; want the same number", acked.Load(), counts.added.Load())
	}
	// A cast may reach a meter that ends before it runs, so fewer handlers than casts may run, never more.
	if counts.noted.Load() > queued.Load() {
		t.Errorf("%d casts returned without an error, and %d Note handlers ran; want no more handlers than casts", queued.Load(), counts.noted.Load())
	}
	if counts.noted.Load() == 0 || counts.ticked.Load() == 0 {
		t.Errorf("the meters ran %d casts and %d broadcasts; want some of each", counts.noted.Load(), counts.ticked.Load())
	}

	for _, pid := range crowd.meters {
		if _, err := crowd.systems[0].Call(patient, pid, actorsys.Message{Name: "Quit", Args: nil}); err != nil && !ended(err) {
			t.Errorf("Quit at the end = %v", err)
		}
	}
	test.AssertEventually(t, func() bool { return runtime.NumGoroutine() <= before }, "the goroutine count of the test's start, %d", before)
}
