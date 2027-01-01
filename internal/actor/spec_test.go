package actor_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/pkg/bus"
)

// ctx stands in for bennu.Ctx, the first parameter of every handler.
type ctx struct {
	user string //exhaustruct:optional
}

// pkg starts the spec name of each actor type of these tests.
const pkg = "github.com/bilus/bennu/internal/actor_test."

type shelf struct {
	actor.Actor

	books []string
}

var (
	errFull    = errors.New("the shelf is full")
	errNoShelf = errors.New("no shelf")
)

func (s *shelf) Count(_ ctx, atLeast int, prefix string) (int, error) {
	n := 0
	for _, b := range s.books {
		if len(b) >= atLeast && strings.HasPrefix(b, prefix) {
			n++
		}
	}
	return n, nil
}

func (s *shelf) Store(c ctx, book string) error {
	if len(s.books) == 2 {
		return errFull
	}
	s.books = append(s.books, c.user+":"+book)
	return nil
}

func (s *shelf) Clear(ctx)           { s.books = nil }
func (s *shelf) String() string      { return "shelf" }
func (s *shelf) Rename(string) error { return nil }

// newShelf creates the shelf of that name; no name is an error and "nil" gives no shelf.
func newShelf(name string) (*shelf, error) {
	switch name {
	case "":
		return nil, errNoShelf
	case "nil":
		return nil, nil
	}
	return &shelf{Actor: actor.Actor{}, books: nil}, nil
}

func shelfSpec(t *testing.T) actor.Spec { return shelfSpecOf(t, "s1") }

func shelfSpecOf(t *testing.T, name string) actor.Spec {
	t.Helper()
	s, err := actor.NewSpec[ctx](func() (*shelf, error) { return newShelf(name) })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSpec_DispatchMode_perHandler(t *testing.T) {
	s := shelfSpec(t)
	if s.Name() != pkg+"shelf" {
		t.Errorf("Name = %q", s.Name())
	}
	cases := map[string]actor.DispatchMode{
		"Count":   actor.DispatchCall, // (R, error): the caller waits for the reply
		"Store":   actor.DispatchCall, // error: the caller waits
		"Clear":   actor.DispatchCast, // no result: queued
		"String":  actor.DispatchNone, // takes no ctx
		"Rename":  actor.DispatchNone, // takes a string first
		"Missing": actor.DispatchNone,
	}
	for method, want := range cases {
		if got := s.DispatchMode(method); got != want {
			t.Errorf("DispatchMode(%s) = %v; want %v", method, got, want)
		}
	}
}

func TestSpec_New_dispatchesHandlers(t *testing.T) {
	a, err := shelfSpec(t).New(ctx{}, actorsys.PID{})
	if err != nil {
		t.Fatal(err)
	}
	lv := ctx{user: "ann"}
	for _, book := range []string{"dune", "emma"} {
		if reply, err := a(lv, actorsys.Message{Name: "Store", Args: []any{book}}); reply != nil || err != nil {
			t.Fatalf("Store(%s) = %v, %v", book, reply, err)
		}
	}
	if _, err := a(lv, actorsys.Message{Name: "Store", Args: []any{"ulysses"}}); !errors.Is(err, errFull) {
		t.Fatalf("a third Store = %v; want the handler's error", err)
	}
	if n, err := a(lv, actorsys.Message{Name: "Count", Args: []any{8, "ann:"}}); n != 2 || err != nil {
		t.Fatalf("Count = %v, %v; want 2 books stored with the caller's ctx", n, err)
	}
	if reply, err := a(lv, actorsys.Message{Name: "Clear", Args: nil}); reply != nil || err != nil {
		t.Fatalf("Clear = %v, %v", reply, err)
	}
	if n, _ := a(lv, actorsys.Message{Name: "Count", Args: []any{0, ""}}); n != 0 {
		t.Fatalf("Count after Clear = %v; want 0", n)
	}
}

func TestSpec_New_isolatedStatePerActor(t *testing.T) {
	s := shelfSpec(t)
	a, _ := s.New(ctx{}, actorsys.PID{})
	b, _ := s.New(ctx{}, actorsys.PID{})
	if _, err := a(ctx{}, actorsys.Message{Name: "Store", Args: []any{"dune"}}); err != nil {
		t.Fatal(err)
	}
	if n, _ := b(ctx{}, actorsys.Message{Name: "Count", Args: []any{0, ""}}); n != 0 {
		t.Fatalf("the second shelf counts %v books; want 0", n)
	}
}

func TestSpec_New_dispatchErrorOnSignatureMismatch(t *testing.T) {
	a, err := shelfSpec(t).New(ctx{}, actorsys.PID{})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		method string
		args   []any
		want   string
	}{
		{"Missing", nil, "actor spec " + pkg + "shelf: no handler Missing: the call does not fit the process"},
		{"String", nil, "actor spec " + pkg + "shelf: no handler String: the call does not fit the process"},
		{"Store", nil, "actor spec " + pkg + "shelf: handler Store takes 1 arguments, not 0: the call does not fit the process"},
		{"Store", []any{7}, "actor spec " + pkg + "shelf: handler Store takes a string as argument 1, not a int: the call does not fit the process"},
		{"Count", []any{1, nil}, "actor spec " + pkg + "shelf: handler Count takes a string as argument 2, not a <nil>: the call does not fit the process"},
	}
	for _, c := range cases {
		if _, err := a(ctx{}, actorsys.Message{Name: c.method, Args: c.args}); err == nil || err.Error() != c.want {
			t.Errorf("dispatch(%s, %v) = %v; want %q", c.method, c.args, err, c.want)
		}
	}
}

func TestSpec_New_errorOnFactoryFailureOrNilActor(t *testing.T) {
	if _, err := shelfSpecOf(t, "").New(ctx{}, actorsys.PID{}); !errors.Is(err, errNoShelf) {
		t.Errorf("New without a name = %v; want the factory's error", err)
	}
	want := "actor spec " + pkg + "shelf: the factory returned a nil actor"
	if _, err := shelfSpecOf(t, "nil").New(ctx{}, actorsys.PID{}); err == nil || err.Error() != want {
		t.Errorf("New(nil) = %v; want %q", err, want)
	}
}

func TestSpec_New_errorOnContextTypeMismatch(t *testing.T) {
	s := shelfSpec(t)
	want := "actor spec " + pkg + "shelf: the context is a string, not a actor_test.ctx"
	if _, err := s.New("ann", actorsys.PID{}); err == nil || err.Error() != want {
		t.Errorf("New = %v; want %q", err, want)
	}
	shelf, err := s.New(ctx{}, actorsys.PID{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := shelf("ann", actorsys.Message{Name: "Clear", Args: nil}); err == nil || err.Error() != want {
		t.Errorf("dispatch = %v; want %q", err, want)
	}
}

type variadic struct{ shelf }

func (*variadic) Sum(ctx, ...int) (int, error) { return 0, nil }

type bareReply struct{ shelf }

func (*bareReply) Size(ctx) int { return 0 }

type twoReplies struct{ shelf }

func (*twoReplies) Pair(ctx) (int, int, error) { return 0, 0, nil }

type formerStart struct{ shelf }

func (*formerStart) Init(ctx) error { return nil }

// specError returns the message of NewSpec's error for the actor type T.
func specError[T actor.HasActor]() string {
	_, err := actor.NewSpec[ctx](func() (*T, error) { return nil, nil })
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestNewSpec_errorOnInvalidHandler(t *testing.T) {
	cases := []struct {
		name string
		err  string
		want string
	}{
		{"variadic", specError[variadic](), "actor spec " + pkg + "variadic: method Sum: a handler has no variadic parameter"},
		{"bareReply", specError[bareReply](), "actor spec " + pkg + "bareReply: method Size: a handler returns (R, error), error or nothing"},
		{"twoReplies", specError[twoReplies](), "actor spec " + pkg + "twoReplies: method Pair: a handler returns (R, error), error or nothing"},
		{"formerStart", specError[formerStart](), "actor spec " + pkg + "formerStart: method Init: rename it to OnInit, which runs at the actor's start"},
		{"unnamed", specError[struct{ shelf }](), "is not a pointer to a named type"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !strings.Contains(c.err, c.want) {
				t.Fatalf("err = %q, want it to contain %q", c.err, c.want)
			}
		})
	}
}

// tagged has a handler with interface parameters.
type tagged struct{ shelf }

func (*tagged) Tag(_ ctx, what fmt.Stringer, note any) (string, error) {
	return fmt.Sprint(what, " ", note), nil
}

func TestSpec_New_dispatchAcceptsInterfaceArguments(t *testing.T) {
	spec, err := actor.NewSpec[ctx](func() (*tagged, error) { return new(tagged), nil })
	if err != nil {
		t.Fatal(err)
	}
	a, err := spec.New(ctx{}, actorsys.PID{})
	if err != nil {
		t.Fatal(err)
	}
	for want, args := range map[string][]any{
		"1s 42":       {time.Second, 42},
		"<nil> <nil>": {nil, nil},
	} {
		if got, err := a(ctx{}, actorsys.Message{Name: "Tag", Args: args}); got != want || err != nil {
			t.Errorf("Tag(%v) = %v, %v; want %s", args, got, err, want)
		}
	}
	const want = "actor spec " + pkg + "tagged: handler Tag takes a fmt.Stringer as argument 1, not a int: the call does not fit the process"
	if _, err := a(ctx{}, actorsys.Message{Name: "Tag", Args: []any{7, nil}}); err == nil || err.Error() != want {
		t.Errorf("Tag(7, nil) = %v; want %s", err, want)
	}
}

// clerk is an actor whose OnInit records what it knows at its start.
type clerk struct {
	actor.Actor

	late    bool
	started string
}

func (c *clerk) OnInit(lv ctx) error {
	if c.late {
		return errNoShelf
	}
	c.started = fmt.Sprint("process ", c.PID(), " user ", lv.user)
	return nil
}

func (c *clerk) Started(ctx) (string, error) { return c.started, nil }

func clerkSpec(t *testing.T, late bool) actor.Spec {
	t.Helper()
	s, err := actor.NewSpec[ctx](func() (*clerk, error) { return &clerk{Actor: actor.Actor{}, late: late, started: ""}, nil })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSpec_New_runsOnInitAfterFactory(t *testing.T) {
	s := clerkSpec(t, false)
	if s.DispatchMode("OnInit") != actor.DispatchNone {
		t.Error("OnInit is a handler; want none, since the start runs it")
	}
	dispatch, err := s.New(ctx{user: "ann"}, at(7))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := dispatch(ctx{}, actorsys.Message{Name: "Started", Args: nil}); err != nil || got != "process <n.7> user ann" {
		t.Errorf("OnInit recorded %v, %v; want the process <n.7> and the user ann", got, err)
	}
	if _, err := clerkSpec(t, true).New(ctx{}, at(8)); !errors.Is(err, errNoShelf) {
		t.Errorf("New with a failed OnInit = %v; want the error of OnInit", err)
	}
}

// claimant is an actor with its own OnActorNameConflict, which records the conflict.
type claimant struct {
	actor.Actor

	lost bus.NameConflict
}

func (c *claimant) OnActorNameConflict(_ ctx, conflict bus.NameConflict) { c.lost = conflict }

func (c *claimant) Lost(ctx) (bus.NameConflict, error) { return c.lost, nil }

func TestSpec_New_callsOnActorNameConflictForItsMessage(t *testing.T) {
	s, err := actor.NewSpec[ctx](func() (*claimant, error) {
		return &claimant{Actor: actor.Actor{}, lost: bus.NameConflict{Name: "", Loser: actorsys.PID{}, Winner: actorsys.PID{}}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.DispatchMode("OnActorNameConflict") != actor.DispatchNone {
		t.Error("OnActorNameConflict is a handler; want none, since the spec calls it for its message")
	}
	dispatch, err := s.New(ctx{}, at(7))
	if err != nil {
		t.Fatal(err)
	}
	conflict := bus.NameConflict{Name: "door", Loser: at(7), Winner: at(8)}
	message := actor.NameConflictMessage(conflict)
	if s.DispatchMode(message.Name) != actor.DispatchCast {
		t.Fatalf("the mode of the conflict message is %v; want a cast", s.DispatchMode(message.Name))
	}
	if _, err := dispatch(ctx{}, message); err != nil {
		t.Fatal(err)
	}
	if got, err := dispatch(ctx{}, actorsys.Message{Name: "Lost", Args: nil}); err != nil || got != conflict {
		t.Errorf("Lost = %v, %v; want %v", got, err, conflict)
	}
}
