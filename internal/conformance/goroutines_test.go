// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package conformance_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"golang.org/x/tools/go/packages"
)

// TestEveryGoroutineStartsThroughSafe rejects go statements outside safe in non-test files.
func TestEveryGoroutineStartsThroughSafe(t *testing.T) {
	if testing.Short() {
		t.Skip("loads every package of the module")
	}
	pkgs, err := packages.Load(&packages.Config{Mode: packages.NeedName | packages.NeedFiles, Dir: "../.."}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, pkg := range pkgs {
		if pkg.PkgPath == "github.com/bilus/bennu/internal/safe" {
			continue
		}
		for _, name := range pkg.GoFiles {
			f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if g, ok := n.(*ast.GoStmt); ok {
					t.Errorf("%s: a go statement outside safe.Go", fset.Position(g.Pos()))
				}
				return true
			})
		}
	}
}

// TestOnlyTheEngineImportsNative keeps the native engine replaceable: other packages reach it through the engine.
func TestOnlyTheEngineImportsNative(t *testing.T) {
	if testing.Short() {
		t.Skip("loads every package of the module")
	}
	const native, engine = "github.com/bilus/bennu/internal/native", "github.com/bilus/bennu/internal/engine"
	pkgs, err := packages.Load(&packages.Config{Mode: packages.NeedName | packages.NeedImports, Dir: "../.."}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range pkgs {
		if _, imports := pkg.Imports[native]; imports && pkg.PkgPath != engine {
			t.Errorf("%s imports %s; only %s may", pkg.PkgPath, native, engine)
		}
	}
}
