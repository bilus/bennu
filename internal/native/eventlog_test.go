package native_test

import (
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

func TestWithEventLog_entryPerMessage(t *testing.T) {
	var entries []eventlog.Entry
	_, b := start(t)
	sys := native.NewActorSystemWithNode("n", bus.Local(), native.WithEventLog(func(entry func() eventlog.Entry) { entries = append(entries, entry()) }))
	savings := opened(t, sys, b, "savings")
	for _, m := range []actorsys.Message{
		{Name: "Deposit", Args: []any{3}, Cause: click()},
		{Name: "Withdraw", Args: []any{5}},
		{Name: "Audit", Args: nil},
		{Name: "Crash", Args: nil},
	} {
		_, _ = sys.Call(t.Context(), savings, m) // the entries hold the errors
	}
	for _, name := range []string{"Bump", "Trip"} {
		if err := sys.Cast(t.Context(), savings, actorsys.Message{Name: name, Args: nil}); err != nil {
			t.Fatal(err)
		}
	}
	// NOTE: The actor records both casts before it replies to this call.
	if _, err := sys.Call(t.Context(), savings, actorsys.Message{Name: "Deposit", Args: []any{0}}); err != nil {
		t.Fatal(err)
	}
	want := []struct {
		input     eventlog.Input
		name, err string
		cause     bus.Cause
	}{
		{eventlog.Call{Args: "[3]", Reply: "3"}, "Deposit", "", click()},
		{eventlog.Call{Args: "[5]", Reply: ""}, "Withdraw", "overdrawn", bus.Cause{}},
		{eventlog.Call{Args: "", Reply: "3"}, "Audit", "overdrawn", bus.Cause{}},
		{eventlog.Call{Args: "", Reply: ""}, "Crash", "panic: the handler panicked", bus.Cause{}},
		{eventlog.Cast{Args: ""}, "Bump", "", bus.Cause{}},
		{eventlog.Cast{Args: ""}, "Trip", "panic: the sent handler panicked", bus.Cause{}},
		{eventlog.Call{Args: "[0]", Reply: "5"}, "Deposit", "", bus.Cause{}},
	}
	if len(entries) != len(want) {
		t.Fatalf("the log holds %+v; want %d entries", entries, len(want))
	}
	for n, got := range entries {
		w, id := want[n], idOf(savings, uint64(n+1))
		if got.ID != id || got.Process != accounts || got.Input != w.input || got.Name != w.name ||
			got.Err != w.err || got.Cause != w.cause || got.RenderDuration != 0 {
			t.Errorf("entry %d = %+v; want %+v with the id %v", n+1, got, w, id)
		}
	}
	// Deposit sleeps for a millisecond.
	if entries[0].HandlerDuration < time.Millisecond {
		t.Errorf("Deposit took %v; want 1ms or more", entries[0].HandlerDuration)
	}
}
