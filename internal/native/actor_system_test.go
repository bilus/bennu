package native_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
)

var (
	errOverdrawn = errors.New("overdrawn")
	errNoAccount = errors.New("no account")
)

// account is the actor of these tests.
type account struct {
	actor.Actor

	bank    *bank
	balance int
}

// bank is what the tests observe of every account.
type bank struct {
	opened  atomic.Int32  //exhaustruct:optional factory calls
	closed  atomic.Bool   //exhaustruct:optional while set, the factory fails
	inside  atomic.Int32  //exhaustruct:optional handlers running now
	most    atomic.Int32  //exhaustruct:optional the largest value of inside
	waiting chan struct{} // Wait and Park send here when they start
	vault   chan struct{} // Wait returns after its close
}

func (b *bank) open(_ livectx.Ctx, key string) (*account, error) {
	b.opened.Add(1)
	if b.closed.Load() {
		return nil, errNoAccount
	}
	if key == "panic" {
		panic("the factory panicked")
	}
	if key == "slow" {
		<-b.vault
	}
	return &account{Actor: actor.Actor{}, bank: b, balance: 0}, nil
}

func (a *account) Deposit(_ livectx.Ctx, n int) (int, error) {
	now := a.bank.inside.Add(1)
	defer a.bank.inside.Add(-1)
	if now > a.bank.most.Load() {
		a.bank.most.Store(now)
	}
	time.Sleep(time.Millisecond)
	a.balance += n
	return a.balance, nil
}

func (a *account) Withdraw(_ livectx.Ctx, n int) error {
	if n > a.balance {
		return errOverdrawn
	}
	a.balance -= n
	return nil
}

func (a *account) Wait(livectx.Ctx) error {
	a.bank.waiting <- struct{}{}
	<-a.bank.vault
	return nil
}

func (*account) Crash(livectx.Ctx) error { panic("the handler panicked") }

func (a *account) Reset(livectx.Ctx) { a.balance = 0 }

// Pull adds the balance of the account at from to this account.
func (a *account) Pull(lv livectx.Ctx, from string) (int, error) {
	other, err := livectx.Call(lv, at(from), actorsys.Message{Name: "Deposit", Args: []any{0}})
	if err != nil {
		return 0, fmt.Errorf("pull from %s: %w", from, err)
	}
	a.balance += other.(int)
	return a.balance, nil
}

func (a *account) Park(livectx.Ctx) {
	a.bank.waiting <- struct{}{}
	<-a.bank.vault
}

// Trip adds one to the balance and panics.
func (a *account) Trip(livectx.Ctx) {
	a.balance++
	panic("the sent handler panicked")
}

// Bump adds one to the balance.
func (a *account) Bump(livectx.Ctx) { a.balance++ }

// rates is the topic that the account with the key "listener" subscribes to.
var rates = actorsys.TopicAddress{Type: "native_test.Rates", Name: "daily"}

func (a *account) Init(lv livectx.Ctx) error {
	if a.Key() != "listener" {
		return nil
	}
	return livectx.Subscribe(lv, rates, a.PID()) //nolint:wrapcheck // the test reads the error as it is
}

// accounts is the spec name of account.
const accounts = "github.com/bilus/bennu/internal/native_test.account"

func at(key string) actorsys.ActorAddress { return actorsys.ActorAddress{Spec: accounts, Key: key} }

func start(t *testing.T) (*native.ActorSystem, *bank) {
	t.Helper()
	b := &bank{waiting: make(chan struct{}, 1), vault: make(chan struct{})}
	spec, err := actor.NewSpec(b.open)
	if err != nil {
		t.Fatal(err)
	}
	sys := native.NewActorSystem()
	if err := sys.Register(spec); err != nil {
		t.Fatal(err)
	}
	return sys, b
}

func TestCallReturnsTheHandlersReplyAndKeepsTheActorsState(t *testing.T) {
	sys, _ := start(t)
	a1 := at("a1")
	for _, want := range []int{2, 4, 6} {
		if got, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{2}}); got != want || err != nil {
			t.Fatalf("Deposit = %v, %v; want %d", got, err, want)
		}
	}
	if got, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Withdraw", Args: []any{5}}); got != nil || err != nil {
		t.Fatalf("Withdraw = %v, %v; want no reply and no error", got, err)
	}
}

func TestEachAddressHasOneActor(t *testing.T) {
	sys, b := start(t)
	a2 := at("a2")
	for _, key := range []string{"a1", "a2", "a1", "a2"} {
		if _, err := sys.Call(t.Context(), at(key), actorsys.Message{Name: "Deposit", Args: []any{1}}); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := sys.Call(t.Context(), a2, actorsys.Message{Name: "Deposit", Args: []any{0}}); got != 2 {
		t.Errorf("the balance of a2 = %v; want 2, its own deposits", got)
	}
	if n := b.opened.Load(); n != 2 {
		t.Errorf("the factory ran %d times; want once per address", n)
	}
}

func TestHandlersOfOneActorRunOneAtATime(t *testing.T) {
	sys, b := start(t)
	a1 := at("a1")
	var calls sync.WaitGroup
	for range 20 {
		calls.Go(func() {
			if _, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{1}}); err != nil {
				t.Error(err)
			}
		})
	}
	calls.Wait()
	if got, _ := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{0}}); got != 20 {
		t.Errorf("the balance = %v; want 20", got)
	}
	if most := b.most.Load(); most != 1 {
		t.Errorf("%d handlers ran at the same time; want 1", most)
	}
	if n := b.opened.Load(); n != 1 {
		t.Errorf("the factory ran %d times for one address; want 1", n)
	}
}

func TestCallReturnsTheHandlersError(t *testing.T) {
	sys, _ := start(t)
	a1 := at("a1")
	_, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Withdraw", Args: []any{1}})
	if !errors.Is(err, errOverdrawn) || err.Error() != "native: call Withdraw on "+accounts+"/a1: overdrawn" {
		t.Fatalf("err = %v", err)
	}
}

func TestAFailedFactoryReachesTheCallerAndTheNextCallStartsAgain(t *testing.T) {
	sys, b := start(t)
	a1 := at("a1")
	b.closed.Store(true)
	_, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{1}})
	if !errors.Is(err, errNoAccount) || err.Error() != "native: start actor "+accounts+"/a1: no account" {
		t.Fatalf("err = %v", err)
	}
	b.closed.Store(false)
	if got, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{1}}); got != 1 || err != nil {
		t.Fatalf("the next Deposit = %v, %v; want 1 from a new actor", got, err)
	}
	if n := b.opened.Load(); n != 2 {
		t.Errorf("the factory ran %d times; want 2", n)
	}
}

func TestAPanicReachesItsCallerAndTheActorSystemGoesOn(t *testing.T) {
	sys, _ := start(t)
	panic, a1 := at("panic"), at("a1")
	if _, err := sys.Call(t.Context(), panic, actorsys.Message{Name: "Deposit", Args: []any{1}}); err == nil || !strings.Contains(err.Error(), "the factory panicked") {
		t.Fatalf("a panic in the factory gave %v", err)
	}
	if _, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{3}}); err != nil {
		t.Fatal(err)
	}
	if _, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Crash", Args: nil}); err == nil || !strings.Contains(err.Error(), "the handler panicked") {
		t.Fatalf("a panic in a handler gave %v", err)
	}
	if got, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{0}}); got != 3 || err != nil {
		t.Fatalf("Deposit after the panic = %v, %v; want the kept balance 3", got, err)
	}
}

func TestCallEndsWithItsContext(t *testing.T) {
	sys, b := start(t)
	a1 := at("a1")
	defer close(b.vault)
	first := make(chan error, 1)
	go func() {
		_, err := sys.Call(context.Background(), a1, actorsys.Message{Name: "Wait", Args: nil})
		first <- err
	}()
	<-b.waiting // the actor is now inside Wait
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	_, err := sys.Call(ctx, a1, actorsys.Message{Name: "Deposit", Args: []any{1}}) // waits behind Wait
	if !errors.Is(err, context.DeadlineExceeded) || err.Error() != "native: call Deposit on "+accounts+"/a1: context deadline exceeded" {
		t.Fatalf("err = %v", err)
	}
	select {
	case err := <-first:
		t.Fatalf("the first call ended early: %v", err)
	default:
	}
}

func TestCallRefusesAnUnknownSpecHandlerOrArgument(t *testing.T) {
	sys, b := start(t)
	a1 := at("a1")
	cases := []struct {
		to     actorsys.ActorAddress
		method string
		args   []any
		want   string
	}{
		{actorsys.ActorAddress{Spec: "ledger", Key: "l1"}, "Deposit", []any{1}, "native: no actor spec ledger"},
		{a1, "Close", nil, "native: actor spec " + accounts + " has no handler Close"},
		{a1, "Deposit", []any{"one"}, "native: call Deposit on " + accounts + "/a1: actor spec " + accounts + ": handler Deposit takes a int as argument 1, not a string"},
	}
	for _, c := range cases {
		if _, err := sys.Call(t.Context(), c.to, actorsys.Message{Name: c.method, Args: c.args}); err == nil || err.Error() != c.want {
			t.Errorf("Call(%v, %s) = %v; want %q", c.to, c.method, err, c.want)
		}
	}
	if n := b.opened.Load(); n != 1 {
		t.Errorf("the factory ran %d times; want 1, for the call with a known handler", n)
	}
}

func TestRegisterRefusesARegisteredSpecAndAnEmptySpec(t *testing.T) {
	sys, b := start(t)
	again, err := actor.NewSpec(b.open)
	if err != nil {
		t.Fatal(err)
	}
	want := "native: actor spec " + accounts + " is registered already"
	if err := sys.Register(again); err == nil || err.Error() != want {
		t.Fatalf("Register = %v; want %q", err, want)
	}
	want = "native: register an actor spec: the name is empty"
	if err := sys.Register(actor.Spec{}); err == nil || err.Error() != want {
		t.Fatalf("Register = %v; want %q", err, want)
	}
}

func TestSendReturnsBeforeItsHandlerEnds(t *testing.T) {
	sys, b := start(t)
	a1 := at("a1")
	defer close(b.vault)
	if err := sys.Send(t.Context(), a1, actorsys.Message{Name: "Park", Args: nil}); err != nil {
		t.Fatal(err)
	}
	<-b.waiting // Send has returned, and the actor is inside Park
}

func TestSentAndWaitingCallsRunInTheOrderOfTheirArrival(t *testing.T) {
	sys, _ := start(t)
	a1 := at("a1")
	if _, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{5}}); err != nil {
		t.Fatal(err)
	}
	if err := sys.Send(t.Context(), a1, actorsys.Message{Name: "Reset", Args: nil}); err != nil {
		t.Fatal(err)
	}
	if got, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{2}}); got != 2 || err != nil {
		t.Fatalf("Deposit after a sent Reset = %v, %v; want 2", got, err)
	}
}

func TestSendsAndCallsFromManyGoroutinesReachOneActor(t *testing.T) {
	sys, b := start(t)
	a1 := at("a1")
	var callers sync.WaitGroup
	for range 20 {
		callers.Go(func() {
			if err := sys.Send(t.Context(), a1, actorsys.Message{Name: "Bump", Args: nil}); err != nil {
				t.Error(err)
			}
			if _, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{1}}); err != nil {
				t.Error(err)
			}
		})
	}
	callers.Wait()
	if got, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{0}}); got != 40 || err != nil {
		t.Errorf("the balance after 20 sent Bumps and 20 Deposits of 1 = %v, %v; want 40", got, err)
	}
	if n := b.opened.Load(); n != 1 {
		t.Errorf("the factory ran %d times for one address; want 1", n)
	}
}

func TestSendRefusesAHandlerItCannotQueue(t *testing.T) {
	sys, b := start(t)
	a1 := at("a1")
	cases := []struct {
		to     actorsys.ActorAddress
		method string
		want   string
	}{
		{a1, "Deposit", "native: send Deposit to " + accounts + "/a1: the handler returns a result, so its caller must use Call"},
		{a1, "Withdraw", "native: send Withdraw to " + accounts + "/a1: the handler returns a result, so its caller must use Call"},
		{a1, "Close", "native: actor spec " + accounts + " has no handler Close"},
		{actorsys.ActorAddress{Spec: "ledger", Key: "l1"}, "Reset", "native: no actor spec ledger"},
	}
	for _, c := range cases {
		if err := sys.Send(t.Context(), c.to, actorsys.Message{Name: c.method, Args: nil}); err == nil || err.Error() != c.want {
			t.Errorf("Send(%v, %s) = %v; want %q", c.to, c.method, err, c.want)
		}
	}
	if n := b.opened.Load(); n != 0 {
		t.Errorf("the factory ran %d times; want 0, since no call was queued", n)
	}
}

func TestSendToAFullInboxEndsWithItsContext(t *testing.T) {
	sys, b := start(t)
	a1 := at("a1")
	defer close(b.vault)
	if err := sys.Send(t.Context(), a1, actorsys.Message{Name: "Park", Args: nil}); err != nil {
		t.Fatal(err)
	}
	<-b.waiting // the actor reads no further call
	for range 64 {
		if err := sys.Send(t.Context(), a1, actorsys.Message{Name: "Reset", Args: nil}); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	err := sys.Send(ctx, a1, actorsys.Message{Name: "Reset", Args: nil})
	if !errors.Is(err, context.DeadlineExceeded) || err.Error() != "native: send Reset to "+accounts+"/a1: context deadline exceeded" {
		t.Fatalf("err = %v", err)
	}
}

func TestAPanicInASentHandlerLeavesTheActorRunning(t *testing.T) {
	sys, _ := start(t)
	a1 := at("a1")
	if _, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{3}}); err != nil {
		t.Fatal(err)
	}
	if err := sys.Send(t.Context(), a1, actorsys.Message{Name: "Trip", Args: nil}); err != nil {
		t.Fatal(err)
	}
	if got, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{0}}); got != 4 || err != nil {
		t.Fatalf("Deposit after the panic = %v, %v; want 4, the balance that Trip left", got, err)
	}
}

func TestACallToAStartingActorEndsWithItsContext(t *testing.T) {
	sys, b := start(t)
	slow := at("slow")
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	_, err := sys.Call(ctx, slow, actorsys.Message{Name: "Deposit", Args: []any{1}})
	if !errors.Is(err, context.DeadlineExceeded) || err.Error() != "native: start actor "+accounts+"/slow: context deadline exceeded" {
		t.Fatalf("err = %v", err)
	}
	close(b.vault) // the factory returns
	if got, err := sys.Call(t.Context(), slow, actorsys.Message{Name: "Deposit", Args: []any{1}}); got != 1 || err != nil {
		t.Fatalf("Deposit after the factory's end = %v, %v; want 1", got, err)
	}
	if n := b.opened.Load(); n != 1 {
		t.Errorf("the factory ran %d times; want 1", n)
	}
}

func TestAnActorCallsAnotherActorThroughItsContext(t *testing.T) {
	sys, _ := start(t)
	a1, a2 := at("a1"), at("a2")
	if _, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{5}}); err != nil {
		t.Fatal(err)
	}
	if got, err := sys.Call(t.Context(), a2, actorsys.Message{Name: "Pull", Args: []any{"a1"}}); got != 5 || err != nil {
		t.Fatalf("Pull = %v, %v; want 5, the balance of a1", got, err)
	}
}

func TestABroadcastToAnActorWithAFullInboxIsRefused(t *testing.T) {
	sys, b := start(t)
	listener := at("listener")
	defer close(b.vault)
	if err := sys.Send(t.Context(), listener, actorsys.Message{Name: "Park", Args: nil}); err != nil {
		t.Fatal(err)
	}
	<-b.waiting // the actor reads no further message
	bump := actorsys.Message{Name: "Bump", Args: nil}
	for n := range 64 {
		if reached, err := sys.Broadcast(rates, bump); reached != 1 || err != nil {
			t.Fatalf("broadcast %d = %d, %v; want 1, the listener", n+1, reached, err)
		}
	}
	if reached, err := sys.Broadcast(rates, bump); reached != 0 || err != nil {
		t.Fatalf("a broadcast to the full inbox = %d, %v; want 0", reached, err)
	}
}
