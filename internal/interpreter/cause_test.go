package interpreter_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/pkg/bus"
)

// outbox is an actor system that keeps the cause of each cast.
type outbox struct{ causes []bus.Cause }

func (*outbox) Call(context.Context, actorsys.PID, actorsys.Message) (any, error) {
	return "no test here calls an actor", nil
}

func (o *outbox) Cast(_ context.Context, _ actorsys.PID, m actorsys.Message) error {
	o.causes = append(o.causes, m.Cause)
	return nil
}

func (*outbox) Broadcast(actorsys.TopicAddress, actorsys.Message) error { return nil }

func (*outbox) Subscribe(bus.Topic, actorsys.PID) error { return nil }

func (*outbox) Kill(actorsys.PID) error { return nil }

func (*outbox) Whereis(context.Context, string, string) (actorsys.PID, bool, error) {
	return actorsys.PID{}, false, nil
}

// castingPage casts a message in its mount and in each handler.
type castingPage struct{}

func cast(lv livectx.Ctx) error {
	to := actorsys.ActorAddress{PID: actorsys.PID{Node: "n", ID: 1}, Name: "", Spec: ""}
	if err := livectx.Cast(lv, to, actorsys.Message{Name: "Bump", Args: nil}); err != nil {
		return fmt.Errorf("cast: %w", err)
	}
	return nil
}

func (p castingPage) Mount(lv livectx.Ctx) (any, error) { return p, cast(lv) }

func (castingPage) Render(livectx.Ctx, any) (*tree.Tree, error) {
	return tree.New([]string{"<p>x</p>"}), nil
}

func (castingPage) HandleClientEvent(lv livectx.Ctx, state any, _ event.ClientEvent) (any, error) {
	return state, cast(lv)
}

func (castingPage) HandleServerEvent(lv livectx.Ctx, state any, _ event.ServerEvent) (any, error) {
	return state, cast(lv)
}

func TestInterpreter_Handle_messagesCarryCause(t *testing.T) {
	sent := new(outbox)
	s := interpreter.New(castingPage{}, interpreter.WithCtxHook(func(lv livectx.Ctx) livectx.Ctx { return livectx.WithActors(lv, sent) }))
	save, err := event.NewMethod(livectx.PageID(), "Save")
	if err != nil {
		t.Fatal(err)
	}
	self := actorsys.PID{Node: "n", ID: 7}
	own := func(number uint64) bus.EventID { return bus.EventID{Process: self, Number: number} }
	actors := bus.Cause{
		Event:  bus.EventID{Process: actorsys.PID{Node: "n", ID: 3}, Number: 88},
		Origin: bus.EventID{Process: actorsys.PID{Node: "n", ID: 9}, Number: 4},
	}
	for _, e := range []event.Event{
		event.Join{View: "", URL: "/", ClientURL: "/", Session: nil, Self: self},
		event.NewClientEvent(save, nil),
		event.NewServerEvent("", actorsys.Message{Name: "Added", Args: nil, Cause: actors}),
		event.NewServerEvent("lv:other", "any payload"),
	} {
		if _, dead := s.Handle(e); dead {
			t.Fatalf("%T ended the process", e)
		}
	}
	want := []bus.Cause{
		{Event: own(1), Origin: own(1)},
		{Event: own(2), Origin: own(2)},
		{Event: own(3), Origin: actors.Origin},
		{Event: own(4), Origin: own(4)},
	}
	if !slices.Equal(sent.causes, want) {
		t.Fatalf("the casts carry the causes\n%+v; want\n%+v", sent.causes, want)
	}
}
