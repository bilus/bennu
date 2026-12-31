package bus_test

import (
	"testing"

	"github.com/bilus/bennu/internal/registrytest"
	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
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
	s := registrytest.NewStore()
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

func TestNetworkRegistry_Whereis_otherNode(t *testing.T) {
	s := registrytest.NewStore()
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
	s := registrytest.NewStore()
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

func TestNetworkRegistry_Join_leaveFreesNamesOfNode(t *testing.T) {
	s := registrytest.NewStore()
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
