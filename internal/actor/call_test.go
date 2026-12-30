package actor_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"testing"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/pkg/bus"
)

// desk stands in for an actor system: it records each request and answers with reply.
type desk struct {
	reply any
	err   error //exhaustruct:optional
	asked []string
}

func (d *desk) Call(_ context.Context, to actorsys.PID, m actorsys.Message) (any, error) {
	d.asked = append(d.asked, fmt.Sprint("call ", to, " ", m.Name))
	return d.reply, d.err
}

func (d *desk) Cast(_ context.Context, to actorsys.PID, m actorsys.Message) error {
	d.asked = append(d.asked, fmt.Sprint("cast ", to, " ", m.Name))
	return d.err
}

func (d *desk) Broadcast(topic actorsys.TopicAddress, m actorsys.Message) error {
	d.asked = append(d.asked, "broadcast "+topic.Type+"/"+topic.Name+" "+m.Name)
	return d.err
}

func (d *desk) Subscribe(topic bus.Topic, sub actorsys.PID) error {
	d.asked = append(d.asked, fmt.Sprint("subscribe ", topic.Address().Type, "/", topic.Address().Name, " as ", sub))
	return d.err
}

func (d *desk) Kill(to actorsys.PID) error {
	d.asked = append(d.asked, fmt.Sprint("kill ", to))
	return d.err
}

// at returns the PID with that ID on the node n.
func at(id uint64) actorsys.PID { return actorsys.PID{Node: "n", ID: id} }

func ctxAt(d *desk) livectx.Ctx {
	return livectx.WithActors(livectx.New(context.Background(), "", new(url.URL), nil, false), d)
}

func TestCall_returnsTypedReply(t *testing.T) {
	d := &desk{reply: 3, asked: nil}
	got, err := actor.Call[int](ctxAt(d), at(4), "Count", []any{1, ""})
	if got != 3 || err != nil {
		t.Fatalf("Call = %d, %v; want 3", got, err)
	}
	if len(d.asked) != 1 || d.asked[0] != "call <n.4> Count" {
		t.Fatalf("the actor system got %v", d.asked)
	}
}

func TestCall_zeroValueWithoutReply(t *testing.T) {
	d := &desk{reply: nil, asked: nil}
	if got, err := actor.Call[any](ctxAt(d), at(4), "Store", []any{"b"}); got != nil || err != nil {
		t.Fatalf("Call = %v, %v; want nil, nil", got, err)
	}
	d.err = errFull
	if _, err := actor.Call[int](ctxAt(d), at(4), "Store", []any{"b"}); !errors.Is(err, errFull) {
		t.Fatalf("Call = %v; want the handler's error", err)
	}
}

func TestCall_errorOnReplyTypeMismatch(t *testing.T) {
	d := &desk{reply: 3, asked: nil}
	_, err := actor.Call[string](ctxAt(d), at(4), "Count", nil)
	const want = "actor: handler Count replied with a int, not a string"
	if err == nil || err.Error() != want {
		t.Fatalf("Call = %v; want %s", err, want)
	}
}

func TestSend_queuesOnProcess(t *testing.T) {
	d := &desk{reply: nil, asked: nil}
	if err := actor.Cast(ctxAt(d), at(5), "Clear", nil); err != nil {
		t.Fatal(err)
	}
	if len(d.asked) != 1 || d.asked[0] != "cast <n.5> Clear" {
		t.Fatalf("the actor system got %v", d.asked)
	}
}

func TestCall_errorWithoutActorSystem(t *testing.T) {
	bare := livectx.New(context.Background(), "", new(url.URL), nil, false)
	const want = "livectx: the context has no actor system"
	if _, err := actor.Call[int](bare, at(4), "Count", nil); err == nil || err.Error() != want {
		t.Fatalf("Call = %v; want %s", err, want)
	}
	if err := actor.Cast(bare, at(5), "Clear", nil); err == nil || err.Error() != want {
		t.Fatalf("Cast = %v; want %s", err, want)
	}
}
