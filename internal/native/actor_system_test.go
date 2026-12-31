package native_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/pkg/bus"
)

var (
	errOverdrawn = errors.New("overdrawn")
	errNoAccount = errors.New("no account")
)

// account is the actor of these tests.
type account struct {
	actor.Actor

	bank    *bank
	name    string
	balance int
}

// bank is what the tests observe of every account.
type bank struct {
	opened  atomic.Int32      //exhaustruct:optional factory calls
	closed  atomic.Bool       //exhaustruct:optional while set, the factory fails
	inside  atomic.Int32      //exhaustruct:optional handlers running now
	most    atomic.Int32      //exhaustruct:optional the largest value of inside
	waiting chan struct{}     // Wait and Park send here when they start
	vault   chan struct{}     // Wait returns after its close
	early   chan actorsys.PID // the Init of the account "slow" sends its PID here
}

// open returns the factory of the account with that name.
func (b *bank) open(name string) func() (*account, error) {
	return func() (*account, error) {
		b.opened.Add(1)
		if b.closed.Load() {
			return nil, errNoAccount
		}
		if name == "panic" {
			panic("the factory panicked")
		}
		if name == "goexit" {
			runtime.Goexit()
		}
		return &account{Actor: actor.Actor{}, bank: b, name: name, balance: 0}, nil
	}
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

// Audit returns the balance beside an error.
func (a *account) Audit(livectx.Ctx) (int, error) { return a.balance, errOverdrawn }

// Quit ends the actor's goroutine.
func (*account) Quit(livectx.Ctx) error {
	runtime.Goexit()
	return nil
}

func (a *account) Wait(livectx.Ctx) error {
	a.bank.waiting <- struct{}{}
	<-a.bank.vault
	return nil
}

func (*account) Crash(livectx.Ctx) error { panic("the handler panicked") }

func (a *account) Reset(livectx.Ctx) { a.balance = 0 }

// Pull adds the balance of the account from to this account.
func (a *account) Pull(lv livectx.Ctx, from actorsys.PID) (int, error) {
	other, err := livectx.Call(lv, actorsys.ActorAddress{PID: from, Name: "", Spec: ""}, actorsys.Message{Name: "Deposit", Args: []any{0}})
	if err != nil {
		return 0, fmt.Errorf("pull from %v: %w", from, err)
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

// rates is the topic that the account "listener" subscribes to.
var rates = actorsys.TopicAddress{Type: "native_test.Rates", Name: "daily"}

// Init subscribes the account "listener"; the account "slow" reports its PID and waits for the vault.
func (a *account) Init(lv livectx.Ctx) error {
	switch a.name {
	case "listener":
		return livectx.Subscribe(lv, bus.NewTopic(rates, nil), a.PID()) //nolint:wrapcheck // the test reads the error as it is
	case "slow":
		a.bank.early <- a.PID()
		<-a.bank.vault
	}
	return nil
}

// accounts is the spec name of account.
const accounts = "github.com/bilus/bennu/internal/native_test.account"

// at returns the PID with that ID on the node n, the node of start's system.
func at(id uint64) actorsys.PID { return actorsys.PID{Node: "n", ID: id} }

func start(t *testing.T) (*native.ActorSystem, *bank) {
	t.Helper()
	b := &bank{waiting: make(chan struct{}, 1), vault: make(chan struct{}), early: make(chan actorsys.PID, 1)}
	return native.NewActorSystemWithNode("n", bus.Local()), b
}

// spawn starts the account with that name.
func (b *bank) spawn(sys *native.ActorSystem, name string) (actorsys.PID, error) {
	spec, err := actor.NewSpec[livectx.Ctx](b.open(name))
	if err != nil {
		return actorsys.PID{}, err
	}
	return sys.Spawn(spec) //nolint:wrapcheck // the test reads the error as it is
}

// opened starts the account with that name and fails the test otherwise.
func opened(t *testing.T, sys *native.ActorSystem, b *bank, name string) actorsys.PID {
	t.Helper()
	pid, err := b.spawn(sys, name)
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

func TestActorSystem_Call_returnsReplyAndKeepsState(t *testing.T) {
	sys, b := start(t)
	a1 := opened(t, sys, b, "a1")
	for _, want := range []int{2, 4, 6} {
		if got, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{2}}); got != want || err != nil {
			t.Fatalf("Deposit = %v, %v; want %d", got, err, want)
		}
	}
	if got, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Withdraw", Args: []any{5}}); got != nil || err != nil {
		t.Fatalf("Withdraw = %v, %v; want no reply and no error", got, err)
	}
}

func TestActorSystem_Spawn_isolatedStatePerActor(t *testing.T) {
	sys, b := start(t)
	a1, a2 := opened(t, sys, b, "a1"), opened(t, sys, b, "a2")
	for _, to := range []actorsys.PID{a1, a2, a1, a2} {
		if _, err := sys.Call(t.Context(), to, actorsys.Message{Name: "Deposit", Args: []any{1}}); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := sys.Call(t.Context(), a2, actorsys.Message{Name: "Deposit", Args: []any{0}}); got != 2 {
		t.Errorf("the balance of a2 = %v; want 2, its own deposits", got)
	}
}

func TestActorSystem_Call_serializesHandlers(t *testing.T) {
	sys, b := start(t)
	a1 := opened(t, sys, b, "a1")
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
}

func TestActorSystem_Call_returnsHandlerErrorWithValue(t *testing.T) {
	sys, b := start(t)
	a1 := opened(t, sys, b, "a1")
	_, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Withdraw", Args: []any{1}})
	if !errors.Is(err, errOverdrawn) || err.Error() != "native: call Withdraw on "+accounts+" <n.1>: overdrawn" {
		t.Fatalf("err = %v", err)
	}
	if _, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{3}}); err != nil {
		t.Fatal(err)
	}
	if got, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Audit", Args: nil}); got != 3 || !errors.Is(err, errOverdrawn) {
		t.Fatalf("Audit = %v, %v; want the balance 3 beside the handler's error", got, err)
	}
}

func TestActorSystem_Spawn_noProcessAfterFailedStart(t *testing.T) {
	sys, b := start(t)
	b.closed.Store(true)
	_, err := b.spawn(sys, "a1")
	if !errors.Is(err, errNoAccount) || err.Error() != "native: start actor "+accounts+" <n.1>: no account" {
		t.Fatalf("err = %v", err)
	}
	_, err = sys.Call(t.Context(), at(1), actorsys.Message{Name: "Deposit", Args: []any{1}})
	if !errors.Is(err, actorsys.ErrNoProcess) {
		t.Fatalf("a call to the PID of the failed spawn = %v; want ErrNoProcess", err)
	}
	b.closed.Store(false)
	a1 := opened(t, sys, b, "a1")
	if got, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{1}}); got != 1 || err != nil {
		t.Fatalf("Deposit on the next spawn = %v, %v; want 1 from a new actor", got, err)
	}
}

func TestActorSystem_Spawn_goroutineEnds(t *testing.T) {
	sys, b := start(t)
	spawned := make(chan error, 1)
	go func() {
		_, err := b.spawn(sys, "goexit")
		spawned <- err
	}()
	want := "native: start actor " + accounts + " <n.1>: the actor's goroutine ended"
	select {
	case err := <-spawned:
		if err == nil || err.Error() != want {
			t.Fatalf("Spawn of a factory that ends its goroutine = %v; want %q", err, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Spawn of a factory that ends its goroutine did not return")
	}

	a2 := opened(t, sys, b, "a2")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, err := sys.Call(ctx, a2, actorsys.Message{Name: "Quit", Args: nil}); !errors.Is(err, actorsys.ErrNoProcess) {
		t.Fatalf("the call that ended the actor's goroutine = %v; want ErrNoProcess", err)
	}
	want = "native: cast Bump to <n.2>: " + actorsys.ErrNoProcess.Error()
	if err := sys.Cast(ctx, a2, actorsys.Message{Name: "Bump", Args: nil}); err == nil || err.Error() != want {
		t.Fatalf("a cast to the ended actor = %v; want %q, since the system removed the actor", err, want)
	}
}

func TestActorSystem_Call_panicBecomesError(t *testing.T) {
	sys, b := start(t)
	if _, err := b.spawn(sys, "panic"); err == nil || !strings.Contains(err.Error(), "the factory panicked") {
		t.Fatalf("a panic in the factory gave %v", err)
	}
	a1 := opened(t, sys, b, "a1")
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

func TestActorSystem_Call_timeoutWhenHandlerBusy(t *testing.T) {
	sys, b := start(t)
	a1 := opened(t, sys, b, "a1")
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
	if !errors.Is(err, context.DeadlineExceeded) || err.Error() != "native: call Deposit on "+accounts+" <n.1>: context deadline exceeded" {
		t.Fatalf("err = %v", err)
	}
	select {
	case err := <-first:
		t.Fatalf("the first call ended early: %v", err)
	default:
	}
}

func TestActorSystem_Call_errorOnUnknownPIDHandlerOrArgument(t *testing.T) {
	sys, b := start(t)
	a1 := opened(t, sys, b, "a1")
	cases := []struct {
		to     actorsys.PID
		method string
		args   []any
		want   string
	}{
		{at(9), "Deposit", []any{1}, "native: call Deposit on <n.9>: no process"},
		{a1, "Close", nil, "native: call Close on " + accounts + " <n.1>: actor spec " + accounts + " has no handler Close: the call does not fit the process"},
		{a1, "Deposit", []any{"one"}, "native: call Deposit on " + accounts + " <n.1>: actor spec " + accounts + ": handler Deposit takes a int as argument 1, not a string: the call does not fit the process"},
	}
	for _, c := range cases {
		if _, err := sys.Call(t.Context(), c.to, actorsys.Message{Name: c.method, Args: c.args}); err == nil || err.Error() != c.want {
			t.Errorf("Call(%v, %s) = %v; want %q", c.to, c.method, err, c.want)
		}
	}
	if _, err := sys.Call(t.Context(), at(9), actorsys.Message{Name: "Deposit", Args: nil}); !errors.Is(err, actorsys.ErrNoProcess) {
		t.Errorf("a call to an unknown PID = %v; want ErrNoProcess", err)
	}
}

func TestActorSystem_Cast_doesNotWaitForHandler(t *testing.T) {
	sys, b := start(t)
	a1 := opened(t, sys, b, "a1")
	defer close(b.vault)
	if err := sys.Cast(t.Context(), a1, actorsys.Message{Name: "Park", Args: nil}); err != nil {
		t.Fatal(err)
	}
	<-b.waiting // Cast has returned, and the actor is inside Park
}

func TestActorSystem_Cast_orderedWithCalls(t *testing.T) {
	sys, b := start(t)
	a1 := opened(t, sys, b, "a1")
	if _, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{5}}); err != nil {
		t.Fatal(err)
	}
	if err := sys.Cast(t.Context(), a1, actorsys.Message{Name: "Reset", Args: nil}); err != nil {
		t.Fatal(err)
	}
	if got, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{2}}); got != 2 || err != nil {
		t.Fatalf("Deposit after a sent Reset = %v, %v; want 2", got, err)
	}
}

func TestActorSystem_Cast_concurrentSenders(t *testing.T) {
	sys, b := start(t)
	a1 := opened(t, sys, b, "a1")
	var callers sync.WaitGroup
	for range 20 {
		callers.Go(func() {
			if err := sys.Cast(t.Context(), a1, actorsys.Message{Name: "Bump", Args: nil}); err != nil {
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
}

func TestActorSystem_Cast_errorOnHandlerWithResult(t *testing.T) {
	sys, b := start(t)
	a1 := opened(t, sys, b, "a1")
	cases := []struct {
		to     actorsys.PID
		method string
		want   string
	}{
		{a1, "Deposit", "native: cast Deposit to " + accounts + " <n.1>: the handler returns a result, so its caller must use Call"},
		{a1, "Withdraw", "native: cast Withdraw to " + accounts + " <n.1>: the handler returns a result, so its caller must use Call"},
		{a1, "Close", "native: cast Close to " + accounts + " <n.1>: actor spec " + accounts + " has no handler Close: the call does not fit the process"},
		{at(9), "Reset", "native: cast Reset to <n.9>: no process"},
	}
	for _, c := range cases {
		if err := sys.Cast(t.Context(), c.to, actorsys.Message{Name: c.method, Args: nil}); err == nil || err.Error() != c.want {
			t.Errorf("Cast(%v, %s) = %v; want %q", c.to, c.method, err, c.want)
		}
	}
}

// withFullMailbox opens an actor that reads no message until the test ends, and fills its mailbox.
func withFullMailbox(t *testing.T, sys *native.ActorSystem, b *bank) actorsys.PID {
	t.Helper()
	a1 := opened(t, sys, b, "a1")
	t.Cleanup(func() { close(b.vault) })
	if err := sys.Cast(t.Context(), a1, actorsys.Message{Name: "Park", Args: nil}); err != nil {
		t.Fatal(err)
	}
	<-b.waiting // the actor reads no further call
	for range 64 {
		if err := sys.Cast(t.Context(), a1, actorsys.Message{Name: "Reset", Args: nil}); err != nil {
			t.Fatal(err)
		}
	}
	return a1
}

func TestActorSystem_Call_timeoutWhenMailboxFull(t *testing.T) {
	sys, b := start(t)
	a1 := withFullMailbox(t, sys, b)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := sys.Call(ctx, a1, actorsys.Message{Name: "Deposit", Args: []any{1}}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a call to the full mailbox = %v; want the deadline's error", err)
	}
}

func TestActorSystem_Cast_timeoutWhenMailboxFull(t *testing.T) {
	sys, b := start(t)
	a1 := withFullMailbox(t, sys, b)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	err := sys.Cast(ctx, a1, actorsys.Message{Name: "Reset", Args: nil})
	if !errors.Is(err, context.DeadlineExceeded) || err.Error() != "native: cast Reset to "+accounts+" <n.1>: context deadline exceeded" {
		t.Fatalf("err = %v", err)
	}
}

func TestActorSystem_Cast_panicKeepsActorRunning(t *testing.T) {
	sys, b := start(t)
	a1 := opened(t, sys, b, "a1")
	if _, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{3}}); err != nil {
		t.Fatal(err)
	}
	if err := sys.Cast(t.Context(), a1, actorsys.Message{Name: "Trip", Args: nil}); err != nil {
		t.Fatal(err)
	}
	if got, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{0}}); got != 4 || err != nil {
		t.Fatalf("Deposit after the panic = %v, %v; want 4, the balance that Trip left", got, err)
	}
}

func TestActorSystem_Call_timeoutDuringInit(t *testing.T) {
	sys, b := start(t)
	spawned := make(chan error, 1)
	go func() {
		_, err := b.spawn(sys, "slow")
		spawned <- err
	}()
	slow := <-b.early // the actor is inside its Init
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	_, err := sys.Call(ctx, slow, actorsys.Message{Name: "Deposit", Args: []any{1}})
	if !errors.Is(err, context.DeadlineExceeded) || err.Error() != "native: call Deposit on "+accounts+" <n.1>: context deadline exceeded" {
		t.Fatalf("err = %v", err)
	}
	close(b.vault) // Init returns
	if err := <-spawned; err != nil {
		t.Fatal(err)
	}
	if got, err := sys.Call(t.Context(), slow, actorsys.Message{Name: "Deposit", Args: []any{1}}); got != 1 || err != nil {
		t.Fatalf("Deposit after the end of Init = %v, %v; want 1", got, err)
	}
}

func TestActorSystem_Cast_queuesDuringInit(t *testing.T) {
	sys, b := start(t)
	spawned := make(chan error, 1)
	go func() {
		_, err := b.spawn(sys, "slow")
		spawned <- err
	}()
	slow := <-b.early // the actor is inside its Init
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := sys.Cast(ctx, slow, actorsys.Message{Name: "Bump", Args: nil}); err != nil {
		t.Fatalf("a cast to an actor inside its Init = %v; want nil, before Init ends", err)
	}
	want := "native: cast Deposit to " + accounts + " <n.1>: the handler returns a result, so its caller must use Call"
	if err := sys.Cast(ctx, slow, actorsys.Message{Name: "Deposit", Args: nil}); err == nil || err.Error() != want {
		t.Fatalf("a cast of a handler with a result = %v; want %q", err, want)
	}
	close(b.vault) // Init returns
	if err := <-spawned; err != nil {
		t.Fatal(err)
	}
	if got, err := sys.Call(t.Context(), slow, actorsys.Message{Name: "Deposit", Args: []any{0}}); got != 1 || err != nil {
		t.Fatalf("the balance after Init = %v, %v; want 1, from the cast that waited", got, err)
	}
}

func TestActorSystem_Call_fromInsideHandler(t *testing.T) {
	sys, b := start(t)
	a1, a2 := opened(t, sys, b, "a1"), opened(t, sys, b, "a2")
	if _, err := sys.Call(t.Context(), a1, actorsys.Message{Name: "Deposit", Args: []any{5}}); err != nil {
		t.Fatal(err)
	}
	if got, err := sys.Call(t.Context(), a2, actorsys.Message{Name: "Pull", Args: []any{a1}}); got != 5 || err != nil {
		t.Fatalf("Pull = %v, %v; want 5, the balance of a1", got, err)
	}
}
func TestActorSystem_Broadcast_skipsFullMailbox(t *testing.T) {
	sys, b := start(t)
	listener := opened(t, sys, b, "listener")
	if err := sys.Cast(t.Context(), listener, actorsys.Message{Name: "Park", Args: nil}); err != nil {
		t.Fatal(err)
	}
	<-b.waiting // the actor reads no further message
	// NOTE: One broadcast more than a mailbox holds.
	for n := range 65 {
		if err := sys.Broadcast(rates, actorsys.Message{Name: "Bump", Args: nil}); err != nil {
			t.Fatalf("broadcast %d = %v", n+1, err)
		}
	}
	close(b.vault) // the actor reads its mailbox again
	balance, err := sys.Call(t.Context(), listener, actorsys.Message{Name: "Deposit", Args: []any{0}})
	if balance != 64 || err != nil {
		t.Fatalf("the balance after 65 broadcast Bumps = %v, %v; want 64, since the full mailbox dropped one", balance, err)
	}
}
