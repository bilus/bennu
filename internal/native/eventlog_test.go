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
	var entries []eventlog.Loggable
	_, b := start(t)
	sys := native.NewActorSystemWithNode("n", bus.Local(), native.WithEventLog(func(entry func() eventlog.Loggable) { entries = append(entries, entry()) }))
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
	call := func(args, reply string) func(eventlog.Entry) eventlog.Loggable {
		return func(e eventlog.Entry) eventlog.Loggable {
			return eventlog.CallEntry{Entry: e, Args: args, Reply: reply}
		}
	}
	cast := func(e eventlog.Entry) eventlog.Loggable { return eventlog.CastEntry{Entry: e, Args: ""} }
	want := []struct {
		of        func(eventlog.Entry) eventlog.Loggable
		name, err string
		cause     bus.Cause
	}{
		{call("[3]", "3"), "Deposit", "", click()},
		{call("[5]", ""), "Withdraw", "overdrawn", bus.Cause{}},
		{call("", "3"), "Audit", "overdrawn", bus.Cause{}},
		{call("", ""), "Crash", "panic: the handler panicked", bus.Cause{}},
		{cast, "Bump", "", bus.Cause{}},
		{cast, "Trip", "panic: the sent handler panicked", bus.Cause{}},
		{call("[0]", "5"), "Deposit", "", bus.Cause{}},
	}
	if len(entries) != len(want) {
		t.Fatalf("the log holds %+v; want %d entries", entries, len(want))
	}
	for n, got := range entries {
		var took time.Duration
		switch got := got.(type) {
		case eventlog.CallEntry:
			took = got.HandlerDuration
		case eventlog.CastEntry:
			took = got.HandlerDuration
		default:
			t.Fatalf("entry %d is a %T; want a call or a cast", n+1, got)
		}
		w := want[n].of(eventlog.Entry{
			ID:              idOf(savings, uint64(n+1)),
			Cause:           want[n].cause,
			Process:         accounts,
			Name:            want[n].name,
			HandlerDuration: took,
			Err:             want[n].err,
		})
		if got != w {
			t.Errorf("entry %d = %+v; want %+v", n+1, got, w)
		}
		// Deposit sleeps for a millisecond.
		if want[n].name == "Deposit" && took < time.Millisecond {
			t.Errorf("entry %d: Deposit took %v; want 1ms or more", n+1, took)
		}
	}
}
