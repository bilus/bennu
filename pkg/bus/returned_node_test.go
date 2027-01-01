package bus_test

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bilus/bennu/pkg/bus"
	testregistry "github.com/bilus/bennu/test/registry"
)

// conflictLog collects the names that a node's processes lost.
type conflictLog struct {
	mu        sync.Mutex
	conflicts []bus.NameConflict
}

func (l *conflictLog) add(conflict bus.NameConflict) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.conflicts = append(l.conflicts, conflict)
}

func (l *conflictLog) all() []bus.NameConflict {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.conflicts)
}

// joinLogged is join for a node whose lost names the test reads.
func joinLogged(t *testing.T, s bus.RegistryStore, node string) (r bus.Registry, conflicts *conflictLog) {
	t.Helper()
	r, conflicts = bus.NetworkRegistry(s), &conflictLog{mu: sync.Mutex{}, conflicts: nil}
	leave, err := r.Join(node, conflicts.add)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(leave)
	return r, conflicts
}

// A node loses the store until its record has expired, and then reaches it again.
func TestNetworkRegistry_Join_nodeReturns(t *testing.T) {
	mine, other := bus.PID{Node: "here", ID: 1}, bus.PID{Node: "there", ID: 1}
	for name, tc := range map[string]struct {
		meanwhile func(t *testing.T, there bus.Registry, leave func())
		want      bus.PID
		conflicts []bus.NameConflict
	}{
		"nobody took the name": {
			meanwhile: func(*testing.T, bus.Registry, func()) {},
			want:      mine,
			conflicts: nil,
		},
		"another process has the name": {
			meanwhile: func(t *testing.T, there bus.Registry, _ func()) {
				t.Helper()
				register(t, there, "door", other)
			},
			want:      other,
			conflicts: []bus.NameConflict{{Name: "door", Loser: mine, Winner: other}},
		},
		"another process had the name": {
			meanwhile: func(t *testing.T, there bus.Registry, leave func()) {
				t.Helper()
				register(t, there, "door", other)
				leave()
			},
			want:      mine,
			conflicts: nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := testregistry.NewStore()
				network := testregistry.NewBadNetworkStore(s)
				here, conflicts := joinLogged(t, network, "here")
				there, leaveThere := join(t, s, "there")
				witness, _ := join(t, s, "witness")
				register(t, here, "door", mine)
				network.CutOff()
				time.Sleep(s.NodeTTL() + time.Millisecond)
				synctest.Wait()
				if got := holder(t, witness, "door"); !got.IsZero() {
					t.Fatalf("Whereis after the node has expired = %v; want a free name", got)
				}
				tc.meanwhile(t, there, leaveThere)
				network.Reconnect()
				synctest.Wait()
				for _, r := range []bus.Registry{here, witness} {
					if got := holder(t, r, "door"); got != tc.want {
						t.Errorf("Whereis after the return = %v; want %v", got, tc.want)
					}
				}
				if got := conflicts.all(); !slices.Equal(got, tc.conflicts) {
					t.Errorf("the node lost %v; want %v", got, tc.conflicts)
				}
				if err := here.Unregister("door", mine); err != nil {
					t.Fatal(err)
				}
				synctest.Wait()
				want := tc.want
				if want == mine {
					want = bus.PID{}
				}
				if got := holder(t, witness, "door"); got != want {
					t.Errorf("Whereis after Unregister(door, %v) = %v; want %v", mine, got, want)
				}
			})
		})
	}
}

// The other nodes take a node without a record for a dead one, so it does not wait for its next refresh.
func TestNetworkRegistry_Join_renewsExpiredNodeAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		join(t, s, "here")
		if err := s.RemoveNode(t.Context(), "here"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if known, err := s.HasNode(t.Context(), "here"); !known || err != nil {
			t.Fatalf("HasNode = %v, %v; want the record again without a wait", known, err)
		}
	})
}

func TestNetworkRegistry_Unregister_whileCutOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		network := testregistry.NewBadNetworkStore(s)
		here, _ := join(t, network, "here")
		there, _ := join(t, s, "there")
		names := []string{"door", "gate", "window"}
		for i, name := range names {
			register(t, here, name, bus.PID{Node: "here", ID: uint64(i) + 1})
		}
		synctest.Wait()
		network.CutOff()
		for i, name := range names {
			if err := here.Unregister(name, bus.PID{Node: "here", ID: uint64(i) + 1}); !errors.Is(err, testregistry.ErrCutOff) {
				t.Fatalf("Unregister while cut off = %v; want the store's error", err)
			}
			if got := holder(t, here, name); !got.IsZero() {
				t.Fatalf("Whereis after Unregister = %v; want a free name", got)
			}
		}
		network.Reconnect()
		time.Sleep(6 * time.Second) // past the next refresh, and before the node's record would expire
		synctest.Wait()
		for _, name := range names {
			if got := holder(t, there, name); !got.IsZero() {
				t.Fatalf("Whereis(%s) on the other node = %v; want a free name", name, got)
			}
		}
	})
}

// writeMarker writes a new name and returns its revision, which counts the writes before it.
func writeMarker(t *testing.T, s *testregistry.Store, name string) uint64 {
	t.Helper()
	r, added, err := s.AddProcess(t.Context(), name, bus.PID{Node: "nowhere", ID: 1})
	if !added || err != nil {
		t.Fatalf("AddProcess(%s) = %v, %v; want a new name", name, added, err)
	}
	return r.Revision
}

// The node freed two names while it was cut off. One is gone when the node returns, and another process has the other.
func TestNetworkRegistry_Unregister_expiredWhileCutOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		network := testregistry.NewBadNetworkStore(s)
		here, _ := join(t, network, "here")
		there, _ := join(t, s, "there")
		pid := bus.PID{Node: "here", ID: 1}
		register(t, here, "door", pid)
		register(t, here, "gate", pid)
		synctest.Wait()
		network.CutOff()
		for _, name := range []string{"door", "gate"} {
			if err := here.Unregister(name, pid); !errors.Is(err, testregistry.ErrCutOff) {
				t.Fatalf("Unregister while cut off = %v; want the store's error", err)
			}
		}
		time.Sleep(s.NodeTTL() + time.Millisecond)
		synctest.Wait()
		register(t, there, "gate", bus.PID{Node: "there", ID: 1})
		before := writeMarker(t, s, "before")
		network.Reconnect()
		time.Sleep(6 * time.Second) // past the next refresh
		if after := writeMarker(t, s, "after"); after != before+1 {
			t.Fatalf("the returned node changed %d names; want none", after-before-1)
		}
	})
}

// badLostReplyStore is a store that writes the first process it gets and then reports an error.
type badLostReplyStore struct {
	*testregistry.Store

	lost *atomic.Bool
}

func (s badLostReplyStore) AddProcess(ctx context.Context, name string, process bus.PID) (bus.Registration, bool, error) {
	r, added, err := s.Store.AddProcess(ctx, name, process)
	if s.lost.CompareAndSwap(false, true) {
		return bus.Registration{}, false, errBroken
	}
	return r, added, err //nolint:wrapcheck // the store under test
}

func TestNetworkRegistry_Register_lostReply(t *testing.T) {
	for name, paused := range map[string]bool{"the news arrives first": false, "the news arrives later": true} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := testregistry.NewStore()
				here, _ := join(t, badLostReplyStore{Store: s, lost: new(atomic.Bool)}, "here")
				there, _ := join(t, s, "there")
				resume := func() {}
				if paused {
					resume = s.PauseWatchers()
				}
				if got, err := here.Register(t.Context(), "door", bus.PID{Node: "here", ID: 1}); !errors.Is(err, errBroken) {
					t.Fatalf("Register = %v, %v; want the store's error", got, err)
				}
				resume()
				synctest.Wait()
				for _, r := range []bus.Registry{here, there} {
					if got := holder(t, r, "door"); !got.IsZero() {
						t.Fatalf("Whereis = %v; want a free name", got)
					}
				}
			})
		})
	}
}

// badAddHookStore is a store that calls beforeAdd before each AddProcess, which fails with its error.
type badAddHookStore struct {
	*testregistry.Store

	beforeAdd func() error
}

func (s badAddHookStore) AddProcess(ctx context.Context, name string, process bus.PID) (bus.Registration, bool, error) {
	if err := s.beforeAdd(); err != nil {
		return bus.Registration{}, false, err
	}
	return s.Store.AddProcess(ctx, name, process) //nolint:wrapcheck // the store under test
}

func TestNetworkRegistry_Join_repeatsFailedClaimSync(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		var broken atomic.Bool
		here, _ := join(t, badAddHookStore{Store: s, beforeAdd: func() error {
			if broken.Load() {
				return errBroken
			}
			return nil
		}}, "here")
		there, _ := join(t, s, "there")
		names := []string{"door", "gate", "window"}
		for i, name := range names {
			register(t, here, name, bus.PID{Node: "here", ID: uint64(i) + 1})
		}
		broken.Store(true)
		for _, name := range names {
			removeName(t, s, name)
		}
		synctest.Wait()
		broken.Store(false)
		time.Sleep(6 * time.Second) // past the next refresh
		synctest.Wait()
		for i, name := range names {
			if got, want := holder(t, there, name), (bus.PID{Node: "here", ID: uint64(i) + 1}); got != want {
				t.Errorf("Whereis(%s) = %v; want %v", name, got, want)
			}
		}
	})
}

// removeName takes the name out of the store, as another node does that took this one for dead.
func removeName(t *testing.T, s *testregistry.Store, name string) {
	t.Helper()
	present, _, err := s.AddProcess(t.Context(), name, bus.PID{Node: "nowhere", ID: 1})
	if err != nil {
		t.Error(err)
	}
	if err := s.RemoveProcess(t.Context(), present); err != nil {
		t.Error(err)
	}
}

func TestNetworkRegistry_Register_nameRemovedMeanwhile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		there, _ := join(t, s, "there")
		remove := sync.OnceFunc(func() {
			removeName(t, s, "door")
			time.Sleep(time.Millisecond) // until the news has arrived
		})
		here, _ := join(t, badSlowAddStore{Store: s, beforeReturn: remove}, "here")
		pid := bus.PID{Node: "here", ID: 1}
		register(t, here, "door", pid)
		synctest.Wait()
		if got := holder(t, there, "door"); got != pid {
			t.Fatalf("Whereis = %v; want %v", got, pid)
		}
	})
}

func TestNetworkRegistry_Register_againDuringFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		var broken atomic.Bool
		here, _ := join(t, badAddHookStore{Store: s, beforeAdd: func() error {
			if broken.Load() {
				return errBroken
			}
			return nil
		}}, "here")
		there, _ := join(t, s, "there")
		pid := bus.PID{Node: "here", ID: 1}
		register(t, here, "door", pid)
		lose := func() {
			broken.Store(true)
			removeName(t, s, "door")
			synctest.Wait()
		}
		lose()
		if _, err := here.Register(t.Context(), "door", pid); !errors.Is(err, errBroken) {
			t.Fatalf("Register = %v; want the store's error", err)
		}
		broken.Store(false)
		time.Sleep(6 * time.Second) // past the next refresh
		synctest.Wait()
		if got := holder(t, there, "door"); got != pid {
			t.Fatalf("Whereis after a failed second Register = %v; want %v", got, pid)
		}
		lose()
		broken.Store(false)
		register(t, here, "door", pid)
		before := writeMarker(t, s, "before")
		time.Sleep(6 * time.Second)
		if after := writeMarker(t, s, "after"); after != before+1 {
			t.Fatalf("the node changed %d names after the second Register; want none", after-before-1)
		}
	})
}

// joinWithPausedAdds joins a node whose calls of AddProcess each wait for an answer, nil or an error, until the test ends.
func joinWithPausedAdds(t *testing.T, s *testregistry.Store, onConflict func(bus.NameConflict)) (bus.Registry, <-chan chan<- error) {
	t.Helper()
	adds := make(chan chan<- error, 8)
	r := bus.NetworkRegistry(badAddHookStore{Store: s, beforeAdd: func() error {
		answer := make(chan error)
		adds <- answer
		select {
		case err := <-answer:
			return err
		case <-t.Context().Done():
			return errBroken
		}
	}})
	leave, err := r.Join("here", onConflict)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(leave)
	return r, adds
}

func TestNetworkRegistry_Register_concurrentCallFails(t *testing.T) {
	pid := bus.PID{Node: "here", ID: 1}
	for name, between := range map[string]func(here bus.Registry) error{
		"two calls":                        func(bus.Registry) error { return nil },
		"Unregister between the two calls": func(here bus.Registry) error { return here.Unregister("door", pid) },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := testregistry.NewStore()
				there, _ := join(t, s, "there")
				here, adds := joinWithPausedAdds(t, s, func(bus.NameConflict) {})
				failed, succeeded := make(chan error, 1), make(chan error, 1)
				startRegister := func(errs chan<- error) chan<- error {
					go func() {
						_, err := here.Register(t.Context(), "door", pid)
						errs <- err
					}()
					return <-adds
				}
				first := startRegister(failed)
				if err := between(here); err != nil {
					t.Fatal(err)
				}
				second := startRegister(succeeded)
				first <- errBroken
				if err := <-failed; !errors.Is(err, errBroken) {
					t.Fatalf("the first Register = %v; want the store's error", err)
				}
				second <- nil
				if err := <-succeeded; err != nil {
					t.Fatalf("the second Register = %v; want the name", err)
				}
				synctest.Wait()
				if got := holder(t, there, "door"); got != pid {
					t.Fatalf("Whereis after one failed Register = %v; want %v", got, pid)
				}
			})
		})
	}
}

// A process that lost its name can register it again while the node still handles the conflict.
func TestNetworkRegistry_Register_duringConflict(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		there, _ := join(t, s, "there")
		pid, other := bus.PID{Node: "here", ID: 1}, bus.PID{Node: "there", ID: 1}
		errs := make(chan error, 2)
		registerDoor := func(here bus.Registry) {
			_, err := here.Register(t.Context(), "door", pid)
			errs <- err
		}
		var here bus.Registry
		var adds <-chan chan<- error
		secondAdd := make(chan chan<- error, 1)
		here, adds = joinWithPausedAdds(t, s, func(bus.NameConflict) {
			if err := there.Unregister("door", other); err != nil {
				t.Error(err)
			}
			go registerDoor(here)
			secondAdd <- <-adds
		})
		go registerDoor(here)
		<-adds <- nil
		synctest.Wait()
		removeName(t, s, "door")
		register(t, there, "door", other)
		<-adds <- nil // the claim sync, which finds the conflict
		answer := <-secondAdd
		synctest.Wait()
		answer <- nil
		if err := errors.Join(<-errs, <-errs); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if got := holder(t, there, "door"); got != pid {
			t.Fatalf("Whereis after the second Register = %v; want %v", got, pid)
		}
	})
}

func TestNetworkRegistry_Unregister_duringClaimSync(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		if err := s.RenewNode(t.Context(), "there"); err != nil {
			t.Fatal(err)
		}
		pid, other := bus.PID{Node: "here", ID: 1}, bus.PID{Node: "there", ID: 1}
		var here bus.Registry
		var adds atomic.Int32
		here, conflicts := joinLogged(t, badAddHookStore{Store: s, beforeAdd: func() error {
			if adds.Add(1) == 2 { // the claim sync
				return here.Unregister("door", pid) //nolint:wrapcheck // the test expects none
			}
			return nil
		}}, "here")
		register(t, here, "door", pid)
		removeName(t, s, "door")
		if _, added, err := s.AddProcess(t.Context(), "door", other); !added || err != nil {
			t.Fatalf("AddProcess = %v, %v; want the free name", added, err)
		}
		synctest.Wait()
		if present, _, err := s.AddProcess(t.Context(), "door", pid); present.Process != other || err != nil {
			t.Fatalf("the store has %v, %v; want the process %v", present, err, other)
		}
		if got := conflicts.all(); adds.Load() != 2 || len(got) != 0 {
			t.Fatalf("after %d calls of AddProcess the node lost %v; want 2 calls and no conflict for a process that freed its name", adds.Load(), got)
		}
	})
}

func TestNetworkRegistry_Join_leaveAfterClaimSync(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		var adds atomic.Int32
		syncing := make(chan (func()), 1)
		here, leave := join(t, badAddHookStore{Store: s, beforeAdd: func() error {
			if adds.Add(1) == 2 {
				syncing <- s.PauseWatchers() // so the news of the sync comes after leave
			}
			return nil
		}}, "here")
		register(t, here, "door", bus.PID{Node: "here", ID: 1})
		removeName(t, s, "door")
		resume := <-syncing
		leave()
		resume()
		if !s.IsEmpty() {
			t.Fatal("the name that the node registered again stayed in the store")
		}
	})
}

// The function that takes a conflict can use the registry, also while the node leaves.
func TestNetworkRegistry_Join_onConflictCallsRegistry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		r := bus.NetworkRegistry(s)
		entered := make(chan struct{})
		leave, err := r.Join("here", func(conflict bus.NameConflict) {
			close(entered)
			time.Sleep(time.Millisecond) // until leave waits
			if err := r.Unregister(conflict.Name, conflict.Loser); err != nil {
				t.Error(err)
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.RenewNode(t.Context(), "there"); err != nil {
			t.Fatal(err)
		}
		pid := bus.PID{Node: "here", ID: 1}
		register(t, r, "door", pid)
		present, _, err := s.AddProcess(t.Context(), "door", pid)
		if err != nil {
			t.Fatal(err)
		}
		if _, replaced, err := s.ReplaceProcess(t.Context(), present, bus.PID{Node: "there", ID: 1}); !replaced || err != nil {
			t.Fatalf("ReplaceProcess = %v, %v; want the change", replaced, err)
		}
		select {
		case <-entered:
		case <-time.After(time.Minute):
			t.Error("the node did not report the conflict")
		}
		leave()
	})
}

// Nodes lose the store and come back while their processes take and free the same few names.
// At the end, each process that was told it has a name, and was not told that it lost it, has the name.
func TestNetworkRegistry_Join_nodesReturnConcurrently(t *testing.T) {
	const processes = 60
	names := []string{"door", "gate", "window"}
	for round := range 20 {
		synctest.Test(t, func(t *testing.T) {
			s := testregistry.NewStore()
			var mu sync.Mutex
			claims := map[bus.NameConflict]bool{} // by name and loser; the winner stays empty
			nodes := map[string]*testregistry.BadNetworkStore{}
			registries := map[string]bus.Registry{}
			logs := map[string]*conflictLog{}
			var wg sync.WaitGroup
			for _, node := range []string{"n1", "n2", "n3"} {
				nodes[node] = testregistry.NewBadNetworkStore(s)
				registries[node], logs[node] = joinLogged(t, nodes[node], node)
			}
			for node, r := range registries {
				wg.Go(func() {
					for id := range uint64(processes) {
						time.Sleep(rand.N(4 * time.Second))                                     //nolint:gosec // a test needs no secret numbers
						name, pid := names[rand.N(len(names))], bus.PID{Node: node, ID: id + 1} //nolint:gosec // as above
						if got, err := r.Register(t.Context(), name, pid); err != nil || got != pid {
							continue
						}
						if rand.N(3) == 0 { //nolint:gosec // as above
							mu.Lock()
							claims[bus.NameConflict{Name: name, Loser: pid, Winner: bus.PID{}}] = true
							mu.Unlock()
							continue
						}
						time.Sleep(rand.N(4 * time.Second)) //nolint:gosec // as above
						_ = r.Unregister(name, pid)         // the node repeats a failed one
					}
				})
				wg.Go(func() {
					for range 4 {
						time.Sleep(rand.N(20 * time.Second)) //nolint:gosec // as above
						nodes[node].CutOff()
						time.Sleep(rand.N(2 * s.NodeTTL())) //nolint:gosec // as above
						nodes[node].Reconnect()
					}
				})
			}
			wg.Wait()
			time.Sleep(s.NodeTTL())
			synctest.Wait()
			for _, log := range logs {
				for _, conflict := range log.all() {
					conflict.Winner = bus.PID{}
					delete(claims, conflict)
				}
			}
			want := map[string]bus.PID{}
			for claim := range claims {
				if other, taken := want[claim.Name]; taken {
					t.Errorf("round %d: both %v and %v have the name %s", round, other, claim.Loser, claim.Name)
				}
				want[claim.Name] = claim.Loser
			}
			for node, r := range registries {
				for _, name := range names {
					if got := holder(t, r, name); got != want[name] {
						t.Errorf("round %d: Whereis(%s) on %s = %v; want %v", round, name, node, got, want[name])
					}
				}
			}
		})
	}
}
