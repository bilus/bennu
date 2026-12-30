package bus_test

import (
	"sync"
	"testing"

	"github.com/bilus/bennu/pkg/bus"
)

// holder returns who holds the name, and the zero PID for a free name.
func holder(t *testing.T, r bus.Registry, name string) bus.PID {
	t.Helper()
	pid, held, err := r.Whereis(t.Context(), name)
	if err != nil || held == pid.IsZero() {
		t.Fatalf("Whereis(%s) = %v, %v, %v; want a PID exactly when the name is held, and no error", name, pid, held, err)
	}
	return pid
}

func TestLocalRegistry_Register_firstProcessHoldsName(t *testing.T) {
	r := bus.LocalRegistry()
	first, second := bus.PID{Node: "n", ID: 1}, bus.PID{Node: "n", ID: 2}
	if got, err := r.Register(t.Context(), "door", first); got != first || err != nil {
		t.Fatalf("Register by the first = %v, %v; want %v", got, err, first)
	}
	if got, err := r.Register(t.Context(), "door", second); got != first || err != nil {
		t.Fatalf("Register by the second = %v, %v; want the holder %v", got, err, first)
	}
	if got, err := r.Register(t.Context(), "gate", second); got != second || err != nil {
		t.Fatalf("Register of another name = %v, %v; want %v", got, err, second)
	}
	if got := holder(t, r, "door"); got != first {
		t.Fatalf("Whereis(door) = %v; want %v", got, first)
	}
	if got := holder(t, r, "window"); !got.IsZero() {
		t.Fatalf("Whereis of a free name = %v; want no holder", got)
	}
}

func TestLocalRegistry_Register_errors(t *testing.T) {
	r := bus.LocalRegistry()
	for name, c := range map[string]struct {
		name string
		pid  bus.PID
		want string
	}{
		"an empty name": {name: "", pid: bus.PID{Node: "n", ID: 1}, want: "bus: register <n.1>: the name is empty"},
		"the zero PID":  {name: "door", pid: bus.PID{}, want: "bus: register door: the PID names no process"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := r.Register(t.Context(), c.name, c.pid); err == nil || err.Error() != c.want {
				t.Fatalf("Register = %v; want %q", err, c.want)
			}
		})
	}
	if got := holder(t, r, "door"); !got.IsZero() {
		t.Fatalf("Whereis after the refused Register = %v; want no holder", got)
	}
}

func TestLocalRegistry_Register_oneHolderAmongConcurrentCallers(t *testing.T) {
	r := bus.LocalRegistry()
	holders := make([]bus.PID, 50)
	var wg sync.WaitGroup
	for i := range uint64(len(holders)) {
		wg.Go(func() {
			got, err := r.Register(t.Context(), "door", bus.PID{Node: "n", ID: i + 1})
			if err != nil {
				t.Error(err)
			}
			holders[i] = got
		})
	}
	wg.Wait()
	for i, got := range holders {
		if got != holders[0] || got.IsZero() {
			t.Fatalf("caller %d got the holder %v, and caller 0 got %v; want one holder for all", i, got, holders[0])
		}
	}
}

func TestLocalRegistry_Unregister_byHolderAlone(t *testing.T) {
	r := bus.LocalRegistry()
	first, second := bus.PID{Node: "n", ID: 1}, bus.PID{Node: "n", ID: 2}
	if _, err := r.Register(t.Context(), "door", first); err != nil {
		t.Fatal(err)
	}
	if err := r.Unregister("door", second); err != nil {
		t.Fatal(err)
	}
	if got := holder(t, r, "door"); got != first {
		t.Fatalf("Whereis after Unregister by another process = %v; want %v", got, first)
	}
	if err := r.Unregister("door", first); err != nil {
		t.Fatal(err)
	}
	if got, err := r.Register(t.Context(), "door", second); got != second || err != nil {
		t.Fatalf("Register after Unregister by the holder = %v, %v; want %v", got, err, second)
	}
}

func TestLocalRegistry_Join_leaveFreesNamesOfNode(t *testing.T) {
	r := bus.LocalRegistry()
	leave, err := r.Join("n", func(bus.NameConflict) { t.Error("the local registry reported a conflict") })
	if err != nil {
		t.Fatal(err)
	}
	here, elsewhere := bus.PID{Node: "n", ID: 1}, bus.PID{Node: "m", ID: 1}
	for name, pid := range map[string]bus.PID{"door": here, "gate": elsewhere} {
		if _, err := r.Register(t.Context(), name, pid); err != nil {
			t.Fatal(err)
		}
	}
	leave()
	if got := holder(t, r, "door"); !got.IsZero() {
		t.Fatalf("Whereis(door) after leave = %v; want no holder", got)
	}
	if got := holder(t, r, "gate"); got != elsewhere {
		t.Fatalf("Whereis(gate) after leave = %v; want %v of the other node", got, elsewhere)
	}
}
