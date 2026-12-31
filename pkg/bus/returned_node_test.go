package bus_test

import (
	"slices"
	"sync"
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

// writeMarker writes a new name and returns its revision, which counts the writes before it.
// The node freed two names while it was cut off. One is gone when the node returns, and another process has the other.
// badLostReplyStore is a store that writes the first process it gets and then reports an error.
// badAddHookStore is a store that calls beforeAdd before each AddProcess, which fails with its error.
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
