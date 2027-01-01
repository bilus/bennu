package bus_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bilus/bennu/pkg/bus"
	testregistry "github.com/bilus/bennu/test/registry"
)

// addDeadNode writes what a crashed node leaves in the store: its record and a process under each name.
func addDeadNode(t *testing.T, s *testregistry.Store, names ...string) {
	t.Helper()
	if err := s.RenewNode(t.Context(), "dead"); err != nil {
		t.Fatal(err)
	}
	for i, name := range names {
		if _, _, err := s.AddProcess(t.Context(), name, bus.PID{Node: "dead", ID: uint64(i) + 1}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNetworkRegistry_Register_nameOfDeadNode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		here, _ := join(t, s, "here")
		there, _ := join(t, s, "there")
		addDeadNode(t, s, "door")
		dead, mine := bus.PID{Node: "dead", ID: 1}, bus.PID{Node: "here", ID: 1}
		time.Sleep(s.NodeTTL() - time.Millisecond)
		if got, err := here.Register(t.Context(), "door", mine); got != dead || err != nil {
			t.Fatalf("Register before the dead node has expired = %v, %v; want %v", got, err, dead)
		}
		time.Sleep(2 * time.Millisecond)
		for _, r := range []bus.Registry{here, there} {
			if got := holder(t, r, "door"); !got.IsZero() {
				t.Fatalf("Whereis after the dead node has expired = %v; want no process", got)
			}
		}
		register(t, here, "door", mine)
		synctest.Wait()
		if got := holder(t, there, "door"); got != mine {
			t.Fatalf("Whereis on the third node = %v; want %v", got, mine)
		}
	})
}

// badStaleNameStore is a store whose RemoveProcess fails for the names of the node dead.
type badStaleNameStore struct{ *testregistry.Store }

var errRemove = errors.New("the store cannot remove the name")

func (s badStaleNameStore) RemoveProcess(ctx context.Context, r bus.Registration) error {
	if r.Process.Node == "dead" {
		return errRemove
	}
	return s.Store.RemoveProcess(ctx, r) //nolint:wrapcheck // the store under test
}

// Several nodes ask for the names of a dead node at once, while the names leave the store or stay in it.
func TestNetworkRegistry_Register_nameOfDeadNodeConcurrently(t *testing.T) {
	const callers = 4
	names := make([]string, 50)
	for i := range names {
		names[i] = fmt.Sprint("counter/", i)
	}
	for name, open := range map[string]func(s *testregistry.Store) bus.RegistryStore{
		"names leave the store": func(s *testregistry.Store) bus.RegistryStore { return s },
		"names stay":            func(s *testregistry.Store) bus.RegistryStore { return badStaleNameStore{Store: s} },
	} {
		t.Run(name, func(t *testing.T) {
			s := testregistry.NewStore()
			registries := map[string]bus.Registry{}
			for _, node := range []string{"n1", "n2", "n3"} {
				registries[node], _ = join(t, open(s), node)
			}
			addDeadNode(t, s, names...)
			for _, r := range registries {
				assertRegistered(t, r, names[0], bus.PID{Node: "dead", ID: 1})
			}
			if err := s.RemoveNode(t.Context(), "dead"); err != nil { // as when its record expires
				t.Fatal(err)
			}
			for _, r := range registries {
				assertRegistered(t, r, names[0], bus.PID{})
			}
			var mu sync.Mutex
			processes := map[string]map[bus.PID]bool{}
			var wg sync.WaitGroup
			for node, r := range registries {
				for i := range uint64(callers) {
					wg.Go(func() {
						for _, name := range names {
							got, err := r.Register(t.Context(), name, bus.PID{Node: node, ID: i + 1})
							if err != nil {
								t.Error(err)
							}
							mu.Lock()
							if processes[name] == nil {
								processes[name] = map[bus.PID]bool{}
							}
							processes[name][got] = true
							mu.Unlock()
						}
					})
				}
			}
			wg.Wait()
			for _, name := range names {
				if len(processes[name]) != 1 {
					t.Errorf("the callers for %s got the processes %v; want one", name, processes[name])
				}
				for pid := range processes[name] {
					if pid.Node == "dead" {
						t.Errorf("the callers for %s got the process %v of the dead node", name, pid)
					}
				}
			}
		})
	}
}

// badReplaceHookStore is a badStaleNameStore that calls beforeReplace before each ReplaceProcess.
type badReplaceHookStore struct {
	badStaleNameStore

	beforeReplace func()
}

func (s badReplaceHookStore) ReplaceProcess(ctx context.Context, old bus.Registration, process bus.PID) (bus.Registration, bool, error) {
	s.beforeReplace()
	return s.Store.ReplaceProcess(ctx, old, process) //nolint:wrapcheck // the store under test
}

func TestNetworkRegistry_Register_nameOfDeadNodeChangesMeanwhile(t *testing.T) {
	mine, other := bus.PID{Node: "here", ID: 1}, bus.PID{Node: "there", ID: 1}
	for name, tc := range map[string]struct {
		change func(s *testregistry.Store, old bus.Registration) error
		want   bus.PID
	}{
		"another node takes the name": {
			change: func(s *testregistry.Store, old bus.Registration) error {
				_, _, err := s.ReplaceProcess(t.Context(), old, other)
				return err //nolint:wrapcheck // the test reports it
			},
			want: other,
		},
		"another node removes the name": {
			change: func(s *testregistry.Store, old bus.Registration) error { return s.RemoveProcess(t.Context(), old) },
			want:   mine,
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := testregistry.NewStore()
			addDeadNode(t, s, "door")
			if err := s.RemoveNode(t.Context(), "dead"); err != nil {
				t.Fatal(err)
			}
			if err := s.RenewNode(t.Context(), "there"); err != nil {
				t.Fatal(err)
			}
			old, _, err := s.AddProcess(t.Context(), "door", mine)
			if err != nil {
				t.Fatal(err)
			}
			change := sync.OnceFunc(func() {
				if err := tc.change(s, old); err != nil {
					t.Error(err)
				}
			})
			r, _ := join(t, badReplaceHookStore{badStaleNameStore: badStaleNameStore{Store: s}, beforeReplace: change}, "here")
			if got, err := r.Register(t.Context(), "door", mine); got != tc.want || err != nil {
				t.Fatalf("Register = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

// badUnannouncedNodesStore is a store whose watch does not tell of new nodes, as when the news of a name arrives first.
type badUnannouncedNodesStore struct {
	*testregistry.Store

	broken *atomic.Bool // HasNode returns an error
}

var errBroken = errors.New("the store is broken")

func (s badUnannouncedNodesStore) HasNode(ctx context.Context, node string) (bool, error) {
	if s.broken.Load() {
		return false, errBroken
	}
	return s.Store.HasNode(ctx, node) //nolint:wrapcheck // the store under test
}

type nodeIgnorer struct{ bus.RegistryWatcher }

func (nodeIgnorer) NodeAdded(string) {}

func (s badUnannouncedNodesStore) Watch(w bus.RegistryWatcher) (func(), error) {
	return s.Store.Watch(nodeIgnorer{RegistryWatcher: w}) //nolint:wrapcheck // the store under test
}

func TestNetworkRegistry_Whereis_nameArrivesBeforeNode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		here, _ := join(t, s, "here")
		pid := bus.PID{Node: "here", ID: 1}
		register(t, here, "door", pid)
		broken := new(atomic.Bool)
		there, _ := join(t, badUnannouncedNodesStore{Store: s, broken: broken}, "there")
		synctest.Wait()
		if got := holder(t, there, "door"); got != pid {
			t.Fatalf("Whereis = %v; want %v, whose node runs", got, pid)
		}
		if got, err := there.Register(t.Context(), "door", bus.PID{Node: "there", ID: 1}); got != pid || err != nil {
			t.Fatalf("Register = %v, %v; want %v", got, err, pid)
		}
		broken.Store(true)
		if _, _, err := there.Whereis(t.Context(), "door"); !errors.Is(err, errBroken) || !strings.HasPrefix(err.Error(), `bus: whereis "door": `) {
			t.Fatalf("Whereis with a broken store = %v; want its error", err)
		}
	})
}

// A node that renewed its record too late still finds its own processes.
func TestNetworkRegistry_Whereis_ownNodeExpired(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		r, _ := join(t, s, "here")
		pid := bus.PID{Node: "here", ID: 1}
		register(t, r, "door", pid)
		if err := s.RemoveNode(t.Context(), "here"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if got := holder(t, r, "door"); got != pid {
			t.Fatalf("Whereis = %v; want %v", got, pid)
		}
	})
}

func TestNetworkRegistry_Join_removesNamesOfDeadNodes(t *testing.T) {
	for name, joinsBefore := range map[string]bool{"a node that watched the crash": true, "a node that joins later": false} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := testregistry.NewStore()
				addDeadNode(t, s, "door", "gate")
				if !joinsBefore {
					time.Sleep(s.NodeTTL() + time.Millisecond)
				}
				_, leave := join(t, s, "here")
				if joinsBefore {
					time.Sleep(s.NodeTTL() + time.Millisecond)
				}
				synctest.Wait()
				leave()
				if !s.IsEmpty() {
					t.Fatal("the names of the dead node stayed in the store")
				}
			})
		})
	}
}

func TestNetworkRegistry_Join_keepsNamesOfReturnedNode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		here, _ := join(t, s, "here")
		there, _ := join(t, s, "there")
		pid := bus.PID{Node: "here", ID: 1}
		register(t, here, "door", pid)
		synctest.Wait()
		resume := s.PauseWatchers()
		if err := s.RemoveNode(t.Context(), "here"); err != nil {
			t.Fatal(err)
		}
		if err := s.RenewNode(t.Context(), "here"); err != nil {
			t.Fatal(err)
		}
		resume()
		synctest.Wait()
		for _, r := range []bus.Registry{here, there} {
			if got := holder(t, r, "door"); got != pid {
				t.Fatalf("Whereis after the node came back = %v; want %v", got, pid)
			}
		}
	})
}

// badHangingRemoveStore is a store whose RemoveProcess waits for the end of its context, for the names of one node.
type badHangingRemoveStore struct {
	*testregistry.Store

	node  string
	ended *atomic.Bool // the removal has returned
}

func (s badHangingRemoveStore) RemoveProcess(ctx context.Context, r bus.Registration) error {
	if r.Process.Node != s.node {
		return s.Store.RemoveProcess(ctx, r) //nolint:wrapcheck // the store under test
	}
	<-ctx.Done()
	time.Sleep(time.Millisecond)
	s.ended.Store(true)
	return ctx.Err() //nolint:wrapcheck // the store under test
}

func TestNetworkRegistry_Join_leaveInterruptsRemoval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := badHangingRemoveStore{Store: testregistry.NewStore(), node: "dead", ended: new(atomic.Bool)}
		addDeadNode(t, s.Store, "door")
		time.Sleep(s.NodeTTL() + time.Millisecond)
		_, leave := join(t, s, "here")
		synctest.Wait()
		start := time.Now()
		leave()
		if took := time.Since(start); !s.ended.Load() || took > time.Second {
			t.Fatalf("leave took %v, and the removal had ended: %v; want an interrupted removal before leave returns", took, s.ended.Load())
		}
	})
}

func TestNetworkRegistry_Join_leaveRemovesNodeAfterHangingRemovals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := badHangingRemoveStore{Store: testregistry.NewStore(), node: "here", ended: new(atomic.Bool)}
		here, leave := join(t, s, "here")
		there, _ := join(t, s.Store, "there")
		register(t, here, "door", bus.PID{Node: "here", ID: 1})
		leave()
		synctest.Wait()
		register(t, there, "door", bus.PID{Node: "there", ID: 1})
	})
}
