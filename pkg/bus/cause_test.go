package bus_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/bilus/bennu/pkg/bus"
)

var (
	click = bus.EventID{Process: bus.PID{Node: "k3f9", ID: 7}, Number: 12}
	call  = bus.EventID{Process: bus.PID{Node: "k3f9", ID: 3}, Number: 88}
)

func TestCause_Next(t *testing.T) {
	first := bus.Cause{}.Next(click)
	if want := (bus.Cause{Event: click, Origin: click}); first != want {
		t.Fatalf("Next of the zero cause = %+v; want %+v, the start of a chain", first, want)
	}
	if got, want := first.Next(call), (bus.Cause{Event: call, Origin: click}); got != want {
		t.Fatalf("Next = %+v; want %+v with the chain's origin", got, want)
	}
}

// causeShop is a shop that reports the cause of each call and cast.
type causeShop struct {
	*shop

	causes chan bus.Cause
}

func (s causeShop) Cast(to bus.PID, m bus.Message) error {
	s.causes <- m.Cause
	return s.shop.Cast(to, m)
}

func (s causeShop) Call(ctx context.Context, to bus.PID, m bus.Message) (any, error) {
	s.causes <- m.Cause
	return s.shop.Call(ctx, to, m)
}

func TestNetwork_messageKeepsCause(t *testing.T) {
	here, there := twoBuses()
	s := causeShop{shop: new(shop), causes: make(chan bus.Cause, 1)}
	if _, err := there.Serve("shop", s); err != nil {
		t.Fatal(err)
	}
	if _, err := there.Subscribe(bus.NewTopic(news, params), func(m bus.Message) { s.causes <- m.Cause }); err != nil {
		t.Fatal(err)
	}
	for name, send := range map[string]func(bus.Cause) error{
		"Publish": func(c bus.Cause) error { return here.Publish(news, bus.Message{Name: "Closed", Args: nil, Cause: c}) },
		"Cast":    func(c bus.Cause) error { return here.Cast(till, bus.Message{Name: "Audit", Args: nil, Cause: c}) },
		"Call": func(c bus.Cause) error {
			if _, err := here.Call(t.Context(), till, bus.Message{Name: "Pack", Args: []any{1, parcel{ID: 1, To: "ann"}}, Cause: c}, nil); err != nil {
				return fmt.Errorf("the till: %w", err)
			}
			return nil
		},
	} {
		for _, want := range []bus.Cause{{}, {Event: call, Origin: click}} {
			if err := send(want); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if got := <-s.causes; got != want {
				t.Errorf("%s: the message arrived with the cause %+v; want %+v", name, got, want)
			}
		}
	}
}
