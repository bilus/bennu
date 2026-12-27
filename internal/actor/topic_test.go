package actor_test

import (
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
type reader struct{}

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

func TestSubscribeRegistersTheContextsOwnAddressAndNothingInAnHTTPRender(t *testing.T) {
	d := &desk{reply: nil, asked: nil}
	if err := actor.Subscribe[shelfNews](ctxAt(d), "n1", new(reader)); err != nil || len(d.asked) != 0 {
		t.Fatalf("Subscribe in an HTTP render = %v and asked %v; want no request", err, d.asked)
	}
	view := livectx.WithSelf(ctxAt(d), 7)
	if err := actor.Subscribe[shelfNews](view, "n1", new(reader)); err != nil {
		t.Fatal(err)
	}
	if len(d.asked) != 1 || d.asked[0] != "subscribe "+pkg+"shelfNews/n1 as 7" {
		t.Fatalf("the actor system got %v", d.asked)
	}
}

func TestDispatchRunsTheMethodThatTheMessageNames(t *testing.T) {
	s := &shelf{Actor: actor.Actor{}, books: nil}
	lv := ctx{user: "ann"}
	if err := actor.Dispatch(lv, s, actorsys.Message{Name: "Store", Args: []any{"dune"}}); err != nil {
		t.Fatal(err)
	}
	if len(s.books) != 1 || s.books[0] != "ann:dune" {
		t.Fatalf("the shelf holds %v; want ann:dune, stored with the given context", s.books)
	}
	s.books = []string{"a", "b"}
	if err := actor.Dispatch(lv, s, actorsys.Message{Name: "Store", Args: []any{"emma"}}); err != errFull {
		t.Fatalf("Dispatch = %v; want the method's error", err)
	}
	cases := map[string]actorsys.Message{
		"actor: a *actor_test.shelf has no handler Missing":                                   {Name: "Missing", Args: nil},
		"actor: a *actor_test.shelf has no handler Rename":                                    {Name: "Rename", Args: []any{"x"}},
		"actor: handler Store of a *actor_test.shelf takes a string as argument 1, not a int": {Name: "Store", Args: []any{7}},
	}
	for want, m := range cases {
		if err := actor.Dispatch(lv, s, m); err == nil || err.Error() != want {
			t.Errorf("Dispatch(%s) = %v; want %s", m.Name, err, want)
		}
	}
}
