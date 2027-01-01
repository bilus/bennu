package bus_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
	testregistry "github.com/bilus/bennu/test/registry"
)

// join returns the registry of a new node.
func join(t *testing.T, s bus.RegistryStore, node string) (r bus.Registry, leave func()) {
	t.Helper()
	r = bus.NetworkRegistry(s)
	leave, err := r.Join(node, func(bus.NameConflict) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(leave)
	return r, leave
}

// register gives pid the name and fails the test when another process has it.
func register(t *testing.T, r bus.Registry, name string, pid bus.PID) {
	t.Helper()
	if got, err := r.Register(t.Context(), name, pid); got != pid || err != nil {
		t.Fatalf("Register(%s, %v) = %v, %v; want the name", name, pid, got, err)
	}
}

// assertRegistered waits until the registry finds the process under the name; the zero PID stands for a free name.
func assertRegistered(t *testing.T, r bus.Registry, name string, want bus.PID) {
	t.Helper()
	test.AssertEventually(t, func() bool { return holder(t, r, name) == want }, "%s to belong to %v", name, want)
}

func TestNetworkRegistry_Register_oneProcessPerName(t *testing.T) {
	s := testregistry.NewStore()
	here, _ := join(t, s, "here")
	there, _ := join(t, s, "there")
	first, second := bus.PID{Node: "here", ID: 1}, bus.PID{Node: "there", ID: 1}
	defer s.PauseWatchers()() // each node knows its own registrations, and the processes it was told of, at once
	register(t, here, "main.Counter/1", first)
	if got := holder(t, here, "main.Counter/1"); got != first {
		t.Fatalf("Whereis on the process's node = %v; want %v", got, first)
	}
	if got, err := there.Register(t.Context(), "main.Counter/1", second); got != first || err != nil {
		t.Fatalf("Register on the other node = %v, %v; want the process %v", got, err, first)
	}
	if got := holder(t, there, "main.Counter/1"); got != first {
		t.Fatalf("Whereis on the other node = %v; want %v", got, first)
	}
	register(t, there, "main.Counter/2", second)
}

func TestNetworkRegistry_Register_concurrentNodes(t *testing.T) {
	s := testregistry.NewStore()
	names := []string{"a", "b", "c", "d", "e"}
	var mu sync.Mutex
	processes := map[string]map[bus.PID]bool{}
	var wg sync.WaitGroup
	for _, node := range []string{"n1", "n2", "n3"} {
		r, _ := join(t, s, node)
		for i := range uint64(20) {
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
	}
}

func TestNetworkRegistry_Whereis_otherNode(t *testing.T) {
	s := testregistry.NewStore()
	here, _ := join(t, s, "here")
	early, late := bus.PID{Node: "here", ID: 1}, bus.PID{Node: "here", ID: 2}
	register(t, here, "early", early)
	there, _ := join(t, s, "there")
	if got := holder(t, there, "early"); got != early {
		t.Fatalf("Whereis of a name from before Join = %v; want %v", got, early)
	}
	register(t, here, "late", late)
	assertRegistered(t, there, "late", late)
	if err := here.Unregister("late", late); err != nil {
		t.Fatal(err)
	}
	assertRegistered(t, there, "late", bus.PID{})
}

func TestNetworkRegistry_Unregister_otherProcess(t *testing.T) {
	s := testregistry.NewStore()
	here, _ := join(t, s, "here")
	there, _ := join(t, s, "there")
	first, second := bus.PID{Node: "here", ID: 1}, bus.PID{Node: "there", ID: 1}
	register(t, here, "door", first)
	assertRegistered(t, there, "door", first)
	if err := there.Unregister("door", second); err != nil {
		t.Fatal(err)
	}
	if got, err := there.Register(t.Context(), "door", second); got != first || err != nil {
		t.Fatalf("Register after Unregister by another process = %v, %v; want the process %v", got, err, first)
	}
	resume := s.PauseWatchers()
	if err := here.Unregister("door", first); err != nil {
		t.Fatal(err)
	}
	if got := holder(t, here, "door"); !got.IsZero() {
		t.Fatalf("Whereis right after Unregister = %v; want no process", got)
	}
	register(t, there, "door", second)
	resume()
	assertRegistered(t, here, "door", second)
}

// A node hears of its own changes after it made them, and must not take an old one for news.
func TestNetworkRegistry_Whereis_ignoresLateChanges(t *testing.T) {
	s := testregistry.NewStore()
	r, _ := join(t, s, "here")
	resume := s.PauseWatchers()
	var last bus.PID
	for id := range uint64(50) {
		last = bus.PID{Node: "here", ID: id + 1}
		register(t, r, "door", last)
		if id < 49 {
			if err := r.Unregister("door", last); err != nil {
				t.Fatal(err)
			}
		}
	}
	resume()
	for range 1000 {
		if got := holder(t, r, "door"); got != last {
			t.Fatalf("Whereis while older changes arrive = %v; want %v", got, last)
		}
	}
}

// badSlowAddStore is a store whose test can act between a change of AddProcess and its return.
type badSlowAddStore struct {
	*testregistry.Store

	beforeReturn func()
}

func (s badSlowAddStore) AddProcess(ctx context.Context, name string, process bus.PID) (bus.Registration, bool, error) {
	r, added, err := s.Store.AddProcess(ctx, name, process)
	s.beforeReturn()
	return r, added, err //nolint:wrapcheck // the store under test
}

// The process of a name can end, and another process can take the name, while a second node registers it.
func TestNetworkRegistry_Register_processEndsMeanwhile(t *testing.T) {
	first, next := bus.PID{Node: "here", ID: 1}, bus.PID{Node: "here", ID: 2}
	mine, neighbor := bus.PID{Node: "there", ID: 1}, bus.PID{Node: "there", ID: 2}
	unregister := func(t *testing.T, here bus.Registry) {
		t.Helper()
		if err := here.Unregister("door", first); err != nil {
			t.Error(err)
		}
	}
	for name, tc := range map[string]struct {
		meanwhile func(t *testing.T, here, there bus.Registry)
		then      bus.PID // the process that has the name after Register
	}{
		"the news arrives first": {
			meanwhile: func(t *testing.T, here, there bus.Registry) {
				t.Helper()
				unregister(t, here)
				register(t, here, "marker", next)
				assertRegistered(t, there, "marker", next) // so the removal before it has arrived too
			},
			then: bus.PID{},
		},
		"a neighbor takes the name": {
			meanwhile: func(t *testing.T, here, there bus.Registry) {
				t.Helper()
				unregister(t, here)
				register(t, there, "door", neighbor)
			},
			then: neighbor,
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := testregistry.NewStore()
			here, _ := join(t, s, "here")
			var there bus.Registry
			var called atomic.Bool // meanwhile can register a name too
			there, _ = join(t, badSlowAddStore{Store: s, beforeReturn: func() {
				if called.CompareAndSwap(false, true) {
					tc.meanwhile(t, here, there)
				}
			}}, "there")
			if tc.then == neighbor {
				defer s.PauseWatchers()()
			}
			register(t, here, "door", first)
			if got, err := there.Register(t.Context(), "door", mine); got != first || err != nil {
				t.Fatalf("Register = %v, %v; want %v", got, err, first)
			}
			if got := holder(t, there, "door"); got != tc.then {
				t.Fatalf("Whereis after Register = %v; want %v", got, tc.then)
			}
		})
	}
}

func TestNetworkRegistry_Register_errors(t *testing.T) {
	s := testregistry.NewStore()
	r, _ := join(t, s, "here")
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	pid := bus.PID{Node: "here", ID: 1}
	for name, tc := range map[string]struct {
		ctx  context.Context //nolint:containedctx // a case of the table
		r    bus.Registry
		name string
		pid  bus.PID
		want string
	}{
		"an empty name":           {ctx: t.Context(), r: r, name: "", pid: pid, want: `bus: register <here.1> as "": the name is empty`},
		"the zero PID":            {ctx: t.Context(), r: r, name: "door", pid: bus.PID{}, want: `bus: register <.0> as "door": the PID names no process`},
		"a PID of another node":   {ctx: t.Context(), r: r, name: "door", pid: bus.PID{Node: "m", ID: 1}, want: `bus: register <m.1> as "door": the process belongs to another node`},
		"a caller that has ended": {ctx: ended, r: r, name: "door", pid: pid, want: `bus: register <here.1> as "door": context canceled`},
		"no Join":                 {ctx: t.Context(), r: bus.NetworkRegistry(s), name: "door", pid: pid, want: `bus: register <here.1> as "door": no node has joined the registry`},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := tc.r.Register(tc.ctx, tc.name, tc.pid); err == nil || err.Error() != tc.want {
				t.Fatalf("Register = %v; want %q", err, tc.want)
			}
		})
	}
	if got := holder(t, r, "door"); !got.IsZero() {
		t.Fatalf("Whereis after the refused calls = %v; want no process", got)
	}
}

var errCallerLeft = errors.New("the caller left")

// badCancelingAddStore is a store whose caller gives up while AddProcess runs.
type badCancelingAddStore struct {
	*testregistry.Store

	leave context.CancelCauseFunc
}

func (s badCancelingAddStore) AddProcess(ctx context.Context, name string, process bus.PID) (bus.Registration, bool, error) {
	s.leave(errCallerLeft)
	return s.Store.AddProcess(ctx, name, process) //nolint:wrapcheck // the store under test
}

func TestNetworkRegistry_Register_callerLeavesMeanwhile(t *testing.T) {
	s := testregistry.NewStore()
	ctx, cancel := context.WithCancelCause(t.Context())
	r, _ := join(t, badCancelingAddStore{Store: s, leave: cancel}, "here")
	pid := bus.PID{Node: "here", ID: 1}
	if got, err := r.Register(ctx, "door", pid); got != pid || err != nil {
		t.Fatalf("Register = %v, %v; want the name that AddProcess wrote", got, err)
	}
}

func TestNetworkRegistry_Join_leaveFreesNamesOfNode(t *testing.T) {
	s := testregistry.NewStore()
	here, leave := join(t, s, "here")
	there, _ := join(t, s, "there")
	mine, other := bus.PID{Node: "here", ID: 1}, bus.PID{Node: "there", ID: 1}
	register(t, here, "door", mine)
	register(t, there, "gate", other)
	assertRegistered(t, here, "gate", other)
	leave()
	leave() // the second leave changes nothing
	register(t, there, "door", bus.PID{Node: "there", ID: 2})
	if got, err := there.Register(t.Context(), "gate", bus.PID{Node: "there", ID: 3}); got != other || err != nil {
		t.Fatalf("Register(gate) after the other node left = %v, %v; want its process %v", got, err, other)
	}
	if known, err := s.HasNode(t.Context(), "here"); known || err != nil {
		t.Fatalf("HasNode after leave = %v, %v; want false", known, err)
	}
	if _, err := here.Register(t.Context(), "window", mine); err == nil {
		t.Fatal("Register after leave gave out a name")
	}
	if err := here.Unregister("door", mine); err != nil {
		t.Fatalf("Unregister after leave = %v; want none", err)
	}
	again, err := here.Join("here", func(bus.NameConflict) {})
	if err != nil {
		t.Fatalf("Join after leave = %v", err)
	}
	again()
}

func TestNetworkRegistry_Join_errors(t *testing.T) {
	s := testregistry.NewStore()
	used, _ := join(t, s, "here")
	for name, tc := range map[string]struct {
		r    bus.Registry
		node string
		want string
	}{
		"a second node of one registry": {r: used, node: "there", want: `bus: join the registry as "there": a node has already joined the registry`},
		"a node's name in use":          {r: bus.NetworkRegistry(s), node: "here", want: `bus: join the registry as "here": another node has this name`},
		"an empty node":                 {r: bus.NetworkRegistry(s), node: "", want: `bus: join the registry as "": the name is empty`},
		"no time between refreshes": {
			r: bus.NetworkRegistry(s, bus.WithRefresh(0)), node: "there",
			want: `bus: join the registry as "there": the time between two refreshes must be positive`,
		},
		"too long between refreshes": {
			r: bus.NetworkRegistry(s, bus.WithRefresh(s.NodeTTL())), node: "there",
			want: `bus: join the registry as "there": the node would expire between two refreshes: it refreshes every 30s and expires after 30s`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := tc.r.Join(tc.node, func(bus.NameConflict) {}); err == nil || err.Error() != tc.want {
				t.Fatalf("Join = %v; want %q", err, tc.want)
			}
		})
	}
}

// badUnwatchableStore is a store whose Watch fails, later than any other operation would.
type badUnwatchableStore struct{ *testregistry.Store }

var errNoWatch = errors.New("no watch")

func (badUnwatchableStore) Watch(bus.RegistryWatcher) (func(), error) {
	time.Sleep(6 * time.Second)
	return nil, errNoWatch
}

func TestNetworkRegistry_Join_failedWatchRemovesNode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		r := bus.NetworkRegistry(badUnwatchableStore{Store: s})
		if _, err := r.Join("here", func(bus.NameConflict) {}); !errors.Is(err, errNoWatch) || !strings.HasPrefix(err.Error(), "bus: join") {
			t.Fatalf("Join = %v; want the error of the watch", err)
		}
		join(t, s, "here")
	})
}

// badPanickingRenewStore is a store that panics in its second renewal, the first one after Join.
type badPanickingRenewStore struct {
	*testregistry.Store

	renewals atomic.Int32
}

func (s *badPanickingRenewStore) RenewNode(ctx context.Context, node string) error {
	if s.renewals.Add(1) == 2 {
		panic("the store is broken")
	}
	return s.Store.RenewNode(ctx, node) //nolint:wrapcheck // the store under test
}

func TestNetworkRegistry_Join_renewsAfterPanicOfStore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &badPanickingRenewStore{Store: testregistry.NewStore(), renewals: atomic.Int32{}}
		leave, err := bus.NetworkRegistry(s).Join("here", func(bus.NameConflict) {})
		if err != nil {
			t.Fatal(err)
		}
		defer leave()

		time.Sleep(11 * time.Second) // two refreshes
		if got := s.renewals.Load(); got != 3 {
			t.Fatalf("the node renewed its record %d times; want 3, one of them after the panic", got)
		}
	})
}

// renewalLog is a store that notes when a node renews its record.
type renewalLog struct {
	*testregistry.Store

	start time.Time
	mu    sync.Mutex
	times []time.Duration
}

func (l *renewalLog) RenewNode(ctx context.Context, node string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.times = append(l.times, time.Since(l.start))
	return l.Store.RenewNode(ctx, node) //nolint:wrapcheck // the store under test
}

func (l *renewalLog) equals(want ...time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Equal(l.times, want)
}

func TestWithRefresh(t *testing.T) {
	for name, tc := range map[string]struct {
		opts  []bus.RegistryOption
		every time.Duration
	}{
		"default":     {opts: nil, every: 5 * time.Second},
		"other value": {opts: []bus.RegistryOption{bus.WithRefresh(time.Second)}, every: time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := &renewalLog{Store: testregistry.NewStore(), start: time.Now(), mu: sync.Mutex{}, times: nil}
				leave, err := bus.NetworkRegistry(s, tc.opts...).Join("here", func(bus.NameConflict) {})
				if err != nil {
					t.Fatal(err)
				}
				time.Sleep(2*tc.every + time.Millisecond)
				leave()
				time.Sleep(2 * tc.every)
				if !s.equals(0, tc.every, 2*tc.every) {
					t.Fatalf("the node renewed its record at %v; want 0 and two refreshes of %v until leave", s.times, tc.every)
				}
				if known, err := s.HasNode(t.Context(), "here"); known || err != nil {
					t.Fatalf("HasNode after leave = %v, %v; want false", known, err)
				}
			})
		})
	}
}
