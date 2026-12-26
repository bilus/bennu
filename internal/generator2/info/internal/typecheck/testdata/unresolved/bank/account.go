package bank

import (
	"time"

	bn "github.com/bilus/bennu"
)

type Account struct {
	bennu.Actor

	balance int
}

func (a *Account) Deposit(lv bennu.Ctx, n int, at time.Time) (int, error) { return a.balance, nil }
func (a Account) Owner() string                                           { return "" }
func (a *Account) audit(bennu.Ctx)                                        {}

// Ledger has a handler's shape and no marker.
type Ledger struct{ entries []string }

func (l *Ledger) Add(bennu.Ctx, string) {}

type Savings = Account
