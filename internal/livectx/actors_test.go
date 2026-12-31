package livectx_test

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/pkg/bus"
)

// clock is an actor system that keeps how long its last call may wait.
type clock struct{ wait time.Duration }

func (c *clock) Call(ctx context.Context, _ actorsys.PID, _ actorsys.Message) (any, error) {
	deadline, _ := ctx.Deadline()
	c.wait = time.Until(deadline)
	return nil, nil //nolint:nilnil // the test reads the wait alone
}

func (*clock) Cast(context.Context, actorsys.PID, actorsys.Message) error { return nil }

func (*clock) Broadcast(actorsys.TopicAddress, actorsys.Message) error { return nil }

func (*clock) Subscribe(bus.Topic, actorsys.PID) error { return nil }

func (*clock) Kill(actorsys.PID) error { return nil }

func (*clock) Whereis(context.Context, string, string) (actorsys.PID, bool, error) {
	return actorsys.PID{}, false, nil
}

func TestCall_defaultTimeout(t *testing.T) {
	t.Parallel()
	soon, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	cases := map[string]struct {
		lv   func(livectx.Ctx) livectx.Ctx
		want time.Duration
	}{
		"no timeout set":            {func(lv livectx.Ctx) livectx.Ctx { return lv }, 5 * time.Second},
		"a longer timeout":          {func(lv livectx.Ctx) livectx.Ctx { return lv.WithActorCallTimeout(30 * time.Second) }, 30 * time.Second},
		"a shorter timeout":         {func(lv livectx.Ctx) livectx.Ctx { return lv.WithActorCallTimeout(2 * time.Second) }, 2 * time.Second},
		"zero restores the default": {func(lv livectx.Ctx) livectx.Ctx { return lv.WithActorCallTimeout(time.Minute).WithActorCallTimeout(0) }, 5 * time.Second},
		"an earlier deadline":       {func(lv livectx.Ctx) livectx.Ctx { return lv.WithContext(soon).WithActorCallTimeout(30 * time.Second) }, time.Second},
		"a connected copy keeps it": {func(lv livectx.Ctx) livectx.Ctx { return livectx.Connect(lv.WithActorCallTimeout(30 * time.Second)) }, 30 * time.Second},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			system := &clock{wait: 0}
			lv := livectx.WithActors(livectx.New(t.Context(), "", new(url.URL), nil, false), system)
			if _, err := livectx.Call(c.lv(lv), actorsys.ActorAddress{PID: actorsys.PID{Node: "n", ID: 1}, Name: "", Spec: ""}, actorsys.Message{Name: "Total", Args: nil}); err != nil {
				t.Fatal(err)
			}
			if system.wait > c.want || system.wait < c.want-500*time.Millisecond {
				t.Fatalf("the call may wait %v; want %v", system.wait, c.want)
			}
		})
	}
}
