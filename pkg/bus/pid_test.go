package bus_test

import (
	"encoding/json"
	"testing"

	"github.com/bilus/bennu/pkg/bus"
)

func TestPID_String_angleBrackets(t *testing.T) {
	if got := (bus.PID{Node: "k3f9", ID: 7}).String(); got != "<k3f9.7>" {
		t.Errorf("String = %s; want <k3f9.7>", got)
	}
}

func TestPID_IsZero(t *testing.T) {
	if !(bus.PID{}).IsZero() || (bus.PID{Node: "k3f9", ID: 7}).IsZero() {
		t.Error("IsZero is true for a PID with a node, or false for the PID without one")
	}
}

func TestPID_MarshalText_roundTrip(t *testing.T) {
	type letter struct {
		From bus.PID
		Seen map[bus.PID]int
	}
	sent := letter{From: bus.PID{Node: "a.b", ID: 7}, Seen: map[bus.PID]int{{Node: "k3f9", ID: 1}: 2}}
	text, err := json.Marshal(sent)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"From":"a.b.7","Seen":{"k3f9.1":2}}`; string(text) != want {
		t.Fatalf("the JSON is %s; want %s", text, want)
	}
	var got letter
	if err := json.Unmarshal(text, &got); err != nil {
		t.Fatal(err)
	}
	if got.From != sent.From || got.Seen[bus.PID{Node: "k3f9", ID: 1}] != 2 {
		t.Fatalf("the PIDs came back as %+v; want %+v", got, sent)
	}
}

func TestPID_MarshalText_zeroPIDIsEmpty(t *testing.T) {
	text, err := json.Marshal(bus.PID{})
	if err != nil || string(text) != `""` {
		t.Fatalf("the zero PID is %s, %v; want an empty string", text, err)
	}
	back := bus.PID{Node: "k3f9", ID: 7}
	if err := json.Unmarshal(text, &back); err != nil || !back.IsZero() {
		t.Fatalf("the empty string read as %v, %v; want the zero PID", back, err)
	}
}

func TestPID_MarshalText_errorOnHalfPID(t *testing.T) {
	for _, half := range []bus.PID{{Node: "k3f9", ID: 0}, {Node: "", ID: 7}} {
		if _, err := half.MarshalText(); err == nil {
			t.Errorf("MarshalText of %v returned no error", half)
		}
	}
}

func TestPID_UnmarshalText_errorOnMalformedText(t *testing.T) {
	for _, text := range []string{"k3f9", ".7", "k3f9.", "k3f9.x", "k3f9.0", "k3f9.-1"} {
		got := bus.PID{Node: "kept", ID: 1}
		if err := got.UnmarshalText([]byte(text)); err == nil {
			t.Errorf("UnmarshalText(%q) returned no error and the PID %v", text, got)
		}
	}
}
