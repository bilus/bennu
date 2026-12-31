package native_test

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

// relay is an actor whose handlers each send one message.
type relay struct {
	actor.Actor
}

func newRelay() (*relay, error) { return &relay{Actor: actor.Actor{}}, nil }

// Notify casts Added to the view.
func (*relay) Notify(lv livectx.Ctx, view actorsys.PID) error {
	return sent(livectx.Cast(lv, addressOf(view), actorsys.Message{Name: "Added", Args: []any{5}}))
}

// Announce broadcasts Added to the subscribers of the cart.
func (*relay) Announce(lv livectx.Ctx) error {
	return sent(livectx.Broadcast(lv, added, actorsys.Message{Name: "Added", Args: []any{5}}))
}

// Through calls Notify on the relay next, with the view.
func (*relay) Through(lv livectx.Ctx, next, view actorsys.PID) error {
	_, err := livectx.Call(lv, addressOf(next), actorsys.Message{Name: "Notify", Args: []any{view}})
	return sent(err)
}

// sent names the test in the error of a message.
func sent(err error) error {
	if err != nil {
		return fmt.Errorf("relay: %w", err)
	}
	return nil
}

func addressOf(pid actorsys.PID) actorsys.ActorAddress {
	return actorsys.ActorAddress{PID: pid, Name: "", Spec: ""}
}

// click returns the cause for messages from the first event of a page.
func click() bus.Cause {
	return bus.Cause{}.Next(bus.EventID{Process: at(100), Number: 1})
}

// idOf returns the id of the event with that number of the process.
func idOf(process actorsys.PID, number uint64) bus.EventID {
	return bus.EventID{Process: process, Number: number}
}

func TestActorSystem_Call_actorsMessagesCarryCause(t *testing.T) {
	here, there := twoSystems(t)
	for name, far := range map[string]*native.ActorSystem{"same node": here, "other node": there} {
		t.Run(name, func(t *testing.T) {
			first, second := spawned(t, here, newRelay), spawned(t, far, newRelay)
			seen := new(listener)
			view := subscribe(t, far, added, seen)[0]
			for _, m := range []actorsys.Message{
				{Name: "Notify", Args: []any{view}, Cause: click()},
				{Name: "Through", Args: []any{second, view}, Cause: click()},
				{Name: "Announce", Args: nil, Cause: click()},
				{Name: "Notify", Args: []any{view}},
			} {
				m.ResultType = reflect.TypeFor[any]()
				if _, err := here.Call(t.Context(), first, m); err != nil {
					t.Fatalf("%s: %v", m.Name, err)
				}
			}
			origin := click().Origin
			want := []bus.Cause{
				{Event: idOf(first, 1), Origin: origin},
				{Event: idOf(second, 1), Origin: origin},
				{Event: idOf(first, 3), Origin: origin},
				{Event: idOf(first, 4), Origin: idOf(first, 4)},
			}
			if !slices.Equal(seen.causes, want) {
				t.Fatalf("the view took messages with the causes\n%+v; want\n%+v", seen.causes, want)
			}
		})
	}
}
