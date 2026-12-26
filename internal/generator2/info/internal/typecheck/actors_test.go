package typecheck_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bilus/bennu/internal/generator2/info/internal/typecheck"
	"github.com/bilus/bennu/internal/generator2/internal/generr"
	"github.com/bilus/bennu/internal/gentest"
)

const bankAccount = `package bank

import (
	"time"

	"github.com/bilus/bennu"
)

type Account struct {
	bennu.Actor

	balance int
}

func (a *Account) Deposit(lv bennu.Ctx, n int, at time.Time) (int, error) { return a.balance, nil }
func (a Account) Owner() string                                         { return "" }
func (a *Account) audit(bennu.Ctx)                                      {}

// Ledger has a handler's shape and no marker.
type Ledger struct{ entries []string }

func (l *Ledger) Add(bennu.Ctx, string) {}

type Savings = Account
`

// bankTeller names a Ref type that exists only after generation.
const bankTeller = `package bank

import "github.com/bilus/bennu"

type Vault struct {
	bennu.Actor
}

func (v *Vault) Lock(bennu.Ctx) {}

func Pay(lv bennu.Ctx) (int, error) { return AccountRef{Key: "a"}.Deposit(lv, 1) }
`

func texts(params []typecheck.Param) string {
	var parts []string
	for _, p := range params {
		parts = append(parts, strings.TrimSpace(p.Name+" "+p.Type.Fragment))
	}
	return strings.Join(parts, ", ")
}

func TestFindActorsReturnsTheMarkedStructsBesideAnUndefinedRef(t *testing.T) {
	dir := gentest.WriteModule(t, "typecheck.test", map[string]string{"bank/account.go": bankAccount, "bank/teller.go": bankTeller})
	actors, err := typecheck.FindActors(filepath.Join(dir, "bank"))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, a := range actors {
		var methods []string
		for _, m := range a.Methods {
			methods = append(methods, m.Func.Name()+"("+texts(m.Params)+") ("+texts(m.Results)+")")
		}
		found = append(found, filepath.Base(a.Pos.Filename)+": "+a.Type.Name()+": "+strings.Join(methods, "; "))
	}
	want := []string{
		"account.go: Account: Deposit(lv bennu.Ctx, n int, at time.Time) (int, error); Owner() (string)",
		"teller.go: Vault: Lock(bennu.Ctx) ()",
	}
	if !slices.Equal(found, want) {
		t.Fatalf("FindActors found\n%s\nwant\n%s", strings.Join(found, "\n"), strings.Join(want, "\n"))
	}
	var imports []string
	for _, i := range actors[0].Methods[0].Imports {
		imports = append(imports, i.Path)
	}
	if want := []string{"github.com/bilus/bennu", "time"}; !slices.Equal(imports, want) {
		t.Fatalf("Deposit uses the imports %v; want %v", imports, want)
	}
}

func TestFindActorsReportsASyntaxError(t *testing.T) {
	dir := gentest.WriteModule(t, "typecheck.test", map[string]string{"bank/account.go": bankAccount, "bank/broken.go": "package bank\n\nfunc {\n"})
	_, err := typecheck.FindActors(filepath.Join(dir, "bank"))
	const want = "bank/broken.go:3:6: expected 'IDENT', found '{'\n"
	if err == nil || !strings.HasPrefix(generr.RelativePaths(dir, err).Error(), want) {
		t.Fatalf("FindActors = %v; want an error that starts with %s", err, want)
	}
}
