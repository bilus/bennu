package actor_test

import (
	"reflect"
	"testing"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
)

// shelfNews is the topic of these tests.
type shelfNews interface {
	actor.Topic
	Stored(c ctx, book string)
}

// reader is the state of a view that takes shelfNews.
type reader struct{ actor.Actor }

func (*reader) Stored(ctx, string) {}

func TestBroadcastQueuesOnTheTopicOfTheType(t *testing.T) {
	d := &desk{reply: nil, asked: nil}
	reached, err := actor.Broadcast[shelfNews](ctxAt(d), "n1", "Stored", []any{"dune"})
	if reached != 3 || err != nil {
		t.Fatalf("Broadcast = %d, %v; want 3, the count of the actor system", reached, err)
	}
	if len(d.asked) != 1 || d.asked[0] != "broadcast "+pkg+"shelfNews/n1 Stored" {
		t.Fatalf("the actor system got %v", d.asked)
	}
}

func TestSubscribeRegistersTheProcessThatTheStateIsBoundTo(t *testing.T) {
	d := &desk{reply: nil, asked: nil}
	r := new(reader)
	actor.Bind(r, 7)
	if err := actor.Subscribe[shelfNews](ctxAt(d), "n1", r); err != nil {
		t.Fatal(err)
	}
	if len(d.asked) != 1 || d.asked[0] != "subscribe "+pkg+"shelfNews/n1 as <7>" {
		t.Fatalf("the actor system got %v", d.asked)
	}
}

func TestSubscribeOfAnUnboundStateDoesNothingInADeadRenderAndFailsAtAJoin(t *testing.T) {
	d := &desk{reply: nil, asked: nil}
	for name, state := range map[string]actor.HasActor{"an unbound state": new(reader), "no state": nil} {
		if err := actor.Subscribe[shelfNews](ctxAt(d), "n1", state); err != nil || len(d.asked) != 0 {
			t.Fatalf("Subscribe of %s in a dead render = %v and asked %v; want no request", name, err, d.asked)
		}
		err := actor.Subscribe[shelfNews](livectx.Connect(ctxAt(d)), "n1", state)
		const want = "actor: subscribe: no process runs the state; subscribe in the Init method of a view's state"
		if err == nil || err.Error() != want || len(d.asked) != 0 {
			t.Fatalf("Subscribe of %s at a join = %v and asked %v; want the error %q", name, err, d.asked, want)
		}
	}
}

// plain is a state without an Actor.
type plain struct{}

func (*plain) Stored(ctx, string) {}

func TestOnlyAStateWithAnEmbeddedActorCanSubscribe(t *testing.T) {
	hasActor := reflect.TypeFor[actor.HasActor]()
	if !reflect.TypeFor[*reader]().Implements(hasActor) || reflect.TypeFor[*plain]().Implements(hasActor) {
		t.Fatal("HasActor must hold for a state with an embedded Actor and for no other state")
	}
}

func TestBindLeavesAStateWithoutAnActorAsItIs(t *testing.T) {
	r, p := new(reader), new(plain)
	actor.Bind(p, 7)
	actor.Bind(r, 7)
	if got := r.PID(); got != 7 || *p != (plain{}) {
		t.Fatalf("after Bind the reader's process is %d and the plain state is %v; want 7 and no change", got, *p)
	}
}

func TestDispatchRunsTheMethodThatTheMessageNames(t *testing.T) {
	s := &shelf{Actor: actor.Actor{}, books: nil}
	lv := ctx{user: "ann"}
	if _, err := actor.Dispatch(lv, s, actorsys.Message{Name: "Store", Args: []any{"dune"}}); err != nil {
		t.Fatal(err)
	}
	if len(s.books) != 1 || s.books[0] != "ann:dune" {
		t.Fatalf("the shelf holds %v; want ann:dune, stored with the given context", s.books)
	}
	s.books = []string{"a", "b"}
	if _, err := actor.Dispatch(lv, s, actorsys.Message{Name: "Store", Args: []any{"emma"}}); err != errFull {
		t.Fatalf("Dispatch = %v; want the method's error", err)
	}
	cases := map[string]actorsys.Message{
		"actor: a *actor_test.shelf has no handler Missing":                                   {Name: "Missing", Args: nil},
		"actor: a *actor_test.shelf has no handler Rename":                                    {Name: "Rename", Args: []any{"x"}},
		"actor: handler Store of a *actor_test.shelf takes a string as argument 1, not a int": {Name: "Store", Args: []any{7}},
	}
	for want, m := range cases {
		if _, err := actor.Dispatch(lv, s, m); err == nil || err.Error() != want {
			t.Errorf("Dispatch(%s) = %v; want %s", m.Name, err, want)
		}
	}
}
