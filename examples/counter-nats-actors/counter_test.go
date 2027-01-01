package main

import (
	"errors"
	"testing"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/pkg/bus"
)

// badClosedTransport refuses every message, as after the loss of the connection.
type badClosedTransport struct{}

func (badClosedTransport) Publish(string, []byte) error { return errors.New("connection closed") }

func (badClosedTransport) Subscribe(string, func([]byte)) (func(), error) { return func() {}, nil }

func TestCounter_Add_withoutAnnouncement(t *testing.T) {
	app, err := bennu.NewApp(bennu.WithBus(bus.Network(badClosedTransport{})))
	if err != nil {
		t.Fatal(err)
	}
	lv := app.Ctx(t.Context())
	counter, err := findCounter(lv, "demo", "replica-0", 5)
	if err != nil {
		t.Fatal(err)
	}
	count, err := counter.Add(lv, 1)
	if want := (Count{N: 6, Owner: "replica-0"}); err != nil || count != want {
		t.Fatalf("Add(1) = %+v, %v; want %+v, since a failed announcement does not undo the change", count, err, want)
	}
}
