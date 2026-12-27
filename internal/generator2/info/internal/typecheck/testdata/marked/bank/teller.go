// This file names a Ref type that exists only after generation.
package bank

import "github.com/bilus/bennu"

type Vault struct {
	bennu.Actor
}

func (v *Vault) Lock(bennu.Ctx) {}

func Pay(lv bennu.Ctx, account bennu.PID) (int, error) {
	return AccountRef{PID: account}.Deposit(lv, 1)
}
