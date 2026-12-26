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

func texts(params []typecheck.Param) string {
	var parts []string
	for _, p := range params {
		parts = append(parts, strings.TrimSpace(p.Name+" "+p.Type.Fragment))
	}
	return strings.Join(parts, ", ")
}

func TestFindActorsReturnsTheMarkedStructsBesideAnUndefinedRef(t *testing.T) {
	dir := gentest.WriteModule(t, "typecheck.test", gentest.LoadFixtureFiles(t, "testdata/marked"))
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
	for _, i := range actors[0].Methods[0].ParamImports {
		imports = append(imports, i.Path)
	}
	if want := []string{"github.com/bilus/bennu", "time"}; !slices.Equal(imports, want) {
		t.Fatalf("Deposit uses the imports %v; want %v", imports, want)
	}
}

func TestFindActorsNamesTheRealFileAndFindsAHandlerOnAnAliasOfTheActor(t *testing.T) {
	dir := gentest.WriteModule(t, "typecheck.test", gentest.LoadFixtureFiles(t, "testdata/aliased"))
	actors, err := typecheck.FindActors(filepath.Join(dir, "bank"))
	if err != nil {
		t.Fatal(err)
	}
	if len(actors) != 1 || actors[0].Pos.Filename != filepath.Join(dir, "bank", "desk.go") {
		t.Fatalf("FindActors = %+v; want the actor Desk in bank/desk.go", actors)
	}
	if methods := actors[0].Methods; len(methods) != 1 || methods[0].Func.Name() != "Open" {
		t.Fatalf("Desk has the methods %+v; want Open alone", methods)
	}
}

func TestFindActorsRefusesAnEmbeddedActorWithoutAKnownType(t *testing.T) {
	dir := gentest.WriteModule(t, "typecheck.test", gentest.LoadFixtureFiles(t, "testdata/unresolved"))
	_, err := typecheck.FindActors(filepath.Join(dir, "bank"))
	const want = "bank/account.go:10:2: the embedded Actor of Account has no known type"
	if err == nil || generr.RelativePaths(dir, err).Error() != want {
		t.Fatalf("FindActors = %v; want %s", err, want)
	}
}

func TestFindActorsReportsASyntaxError(t *testing.T) {
	files := gentest.LoadFixtureFiles(t, "testdata/marked")
	files["bank/broken.go"] = "package bank\n\nfunc {\n"
	dir := gentest.WriteModule(t, "typecheck.test", files)
	_, err := typecheck.FindActors(filepath.Join(dir, "bank"))
	const want = "bank/broken.go:3:6: expected 'IDENT', found '{'\n"
	if err == nil || !strings.HasPrefix(generr.RelativePaths(dir, err).Error(), want) {
		t.Fatalf("FindActors = %v; want an error that starts with %s", err, want)
	}
}
