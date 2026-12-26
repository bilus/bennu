package typecheck

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"

	"golang.org/x/tools/go/packages"
)

// ActorDecl is a checked struct declaration that embeds the runtime's Actor.
type ActorDecl struct {
	Type *types.TypeName
	// Pos is the place of the struct's name.
	Pos token.Position
	// Methods are the exported methods declared on the struct, in source order.
	Methods []MethodDecl
}

// MethodDecl is a checked method declaration with its types as the source writes them.
type MethodDecl struct {
	Func *types.Func
	// Pos is the place of the method's name.
	Pos     token.Position
	Params  []Param
	Results []Param
	// Imports are the imports that the parameters and results use.
	Imports []ImportReference
}

// FindActors returns the actors that the packages under an absolute directory declare, in source order.
// It reports syntax errors alone, so a name that is undefined before generation hides no actor.
func FindActors(dir string) ([]ActorDecl, error) {
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("internal error: the path %s is not absolute", dir)
	}
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedImports | packages.NeedModule |
			packages.NeedDeps | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedTypesSizes,
		Dir: dir,
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, fmt.Errorf("load the package: %w", err)
	}
	var actors []ActorDecl
	var errs []error
	for _, pkg := range pkgs {
		for _, e := range pkg.Errors {
			if e.Kind == packages.ListError {
				return nil, fmt.Errorf("load the package %s: %s", pkg.PkgPath, e.Msg)
			}
			if e.Kind == packages.ParseError {
				errs = append(errs, packageError(e))
			}
		}
		actors = append(actors, actorsOf(pkg)...)
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return actors, nil
}

// actorsOf returns the package's structs that embed the runtime's Actor.
func actorsOf(pkg *packages.Package) []ActorDecl {
	var actors []ActorDecl
	for _, file := range pkg.Syntax {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				obj, ok := pkg.TypesInfo.Defs[ts.Name].(*types.TypeName)
				if !ok || obj.IsAlias() || !embedsRuntimeType(obj.Type(), "Actor") {
					continue
				}
				actors = append(actors, ActorDecl{Type: obj, Pos: pkg.Fset.Position(ts.Name.Pos()), Methods: methodsOf(pkg, obj)})
			}
		}
	}
	return actors
}

// methodsOf returns the exported methods that the package declares on the type.
func methodsOf(pkg *packages.Package, on *types.TypeName) []MethodDecl {
	var methods []MethodDecl
	for _, file := range pkg.Syntax {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !fn.Name.IsExported() {
				continue
			}
			obj, ok := pkg.TypesInfo.Defs[fn.Name].(*types.Func)
			if !ok || receiverOf(obj) != on {
				continue
			}
			sig := obj.Signature()
			var results []Param
			if fn.Type.Results != nil {
				results = paramsOf(pkg.Fset, fn.Type.Results, func(i int) types.Type { return sig.Results().At(i).Type() })
			}
			methods = append(methods, MethodDecl{
				Func:    obj,
				Pos:     pkg.Fset.Position(fn.Name.Pos()),
				Params:  paramsOf(pkg.Fset, fn.Type.Params, func(i int) types.Type { return sig.Params().At(i).Type() }),
				Results: results,
				Imports: collectImportsInNodes(pkg, fn.Type),
			})
		}
	}
	return methods
}

// receiverOf returns the named type of a method's receiver, behind a pointer too.
func receiverOf(method *types.Func) *types.TypeName {
	t := method.Signature().Recv().Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok {
		return nil
	}
	return named.Obj()
}

// embedsRuntimeType reports whether t is a struct with the runtime's named type as an embedded field.
func embedsRuntimeType(t types.Type, name string) bool {
	s, ok := t.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for f := range s.Fields() {
		if f.Embedded() && isRuntimeType(f.Type(), name) {
			return true
		}
	}
	return false
}

// isRuntimeType reports whether t is the runtime's alias of the name, or an alias of it.
func isRuntimeType(t types.Type, name string) bool {
	for {
		alias, ok := t.(*types.Alias)
		if !ok {
			return false
		}
		obj := alias.Obj()
		if obj.Name() == name && obj.Pkg() != nil && obj.Pkg().Path() == runtimePath {
			return true
		}
		t = alias.Rhs()
	}
}
