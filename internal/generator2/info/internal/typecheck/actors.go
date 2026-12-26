package typecheck

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"

	"golang.org/x/tools/go/packages"

	"github.com/bilus/bennu/internal/generator2/internal/generr"
)

// ActorDecl is a checked struct declaration that embeds the runtime's Actor.
type ActorDecl struct {
	Type *types.TypeName
	// Pos is the place of the struct's name.
	Pos token.Position
	// Methods are the exported methods declared on the struct, in source order.
	Methods []MethodDecl
}

// TopicDecl is a checked interface declaration that embeds the runtime's Topic.
type TopicDecl struct {
	Type *types.TypeName
	// Pos is the place of the interface's name.
	Pos token.Position
	// Methods are the exported methods that the interface declares itself, in source order.
	Methods []MethodDecl
}

// MethodDecl is a checked method declaration with its types as the source writes them.
type MethodDecl struct {
	Func *types.Func
	// Pos is the place of the method's name.
	Pos     token.Position
	Params  []Param
	Results []Param
	// ParamImports are the imports that the parameters use.
	ParamImports []ImportReference
	// ResultImports are the imports that each result uses.
	ResultImports [][]ImportReference
}

// FindActorsAndTopics returns the actors and topics that the packages under an absolute directory declare, in source order.
// It reports syntax errors alone, so a name that is undefined before generation hides no actor.
func FindActorsAndTopics(dir string) ([]ActorDecl, []TopicDecl, error) {
	if !filepath.IsAbs(dir) {
		return nil, nil, fmt.Errorf("internal error: the path %s is not absolute", dir)
	}
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedImports | packages.NeedModule |
			packages.NeedDeps | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedTypesSizes,
		Dir: dir,
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, nil, fmt.Errorf("load the package: %w", err)
	}
	var actors []ActorDecl
	var topics []TopicDecl
	var errs []error
	for _, pkg := range pkgs {
		for _, e := range pkg.Errors {
			if e.Kind == packages.ListError {
				return nil, nil, fmt.Errorf("load the package %s: %s", pkg.PkgPath, e.Msg)
			}
			if e.Kind == packages.ParseError {
				errs = append(errs, packageError(e))
			}
		}
		found, unresolved := actorsOf(pkg)
		actors = append(actors, found...)
		errs = append(errs, unresolved...)
		topics = append(topics, topicsOf(pkg)...)
	}
	if len(errs) > 0 {
		return nil, nil, errors.Join(errs...)
	}
	return actors, topics, nil
}

// actorsOf returns the package's structs that embed the runtime's Actor.
// It returns an error for an embedded Actor without a known type, since such a struct may be an actor.
func actorsOf(pkg *packages.Package) ([]ActorDecl, []error) {
	var actors []ActorDecl
	var errs []error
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
				if field := unresolvedActor(pkg, ts); field != nil {
					errs = append(errs, generr.NewGoError(pkg.Fset.PositionFor(field.Pos(), false), "the embedded Actor of %s has no known type", ts.Name.Name))
					continue
				}
				obj, ok := pkg.TypesInfo.Defs[ts.Name].(*types.TypeName)
				if !ok || obj.IsAlias() || !embedsRuntimeType(obj.Type(), "Actor") {
					continue
				}
				actors = append(actors, ActorDecl{Type: obj, Pos: pkg.Fset.PositionFor(ts.Name.Pos(), false), Methods: methodsOf(pkg, obj)})
			}
		}
	}
	return actors, errs
}

// topicsOf returns the package's interfaces that embed the runtime's Topic.
func topicsOf(pkg *packages.Package) []TopicDecl {
	var topics []TopicDecl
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
				iface, ok := ts.Type.(*ast.InterfaceType)
				obj, isType := pkg.TypesInfo.Defs[ts.Name].(*types.TypeName)
				if !ok || !isType || obj.IsAlias() || !embedsRuntimeType(obj.Type(), "Topic") {
					continue
				}
				var methods []MethodDecl
				for _, field := range iface.Methods.List {
					ft, ok := field.Type.(*ast.FuncType)
					if !ok || len(field.Names) != 1 || !field.Names[0].IsExported() {
						continue
					}
					if fn, ok := pkg.TypesInfo.Defs[field.Names[0]].(*types.Func); ok {
						methods = append(methods, methodDecl(pkg, fn, field.Names[0], ft))
					}
				}
				topics = append(topics, TopicDecl{Type: obj, Pos: pkg.Fset.PositionFor(ts.Name.Pos(), false), Methods: methods})
			}
		}
	}
	return topics
}

// unresolvedActor returns the struct's embedded field named Actor that the type checker could not resolve, or nil.
func unresolvedActor(pkg *packages.Package, ts *ast.TypeSpec) ast.Expr {
	st, ok := ts.Type.(*ast.StructType)
	if !ok {
		return nil
	}
	for _, field := range st.Fields.List {
		if len(field.Names) > 0 {
			continue
		}
		name, ok := field.Type.(*ast.Ident)
		if sel, isSel := field.Type.(*ast.SelectorExpr); isSel {
			name, ok = sel.Sel, true
		}
		if !ok || name.Name != "Actor" {
			continue
		}
		if t, isBasic := pkg.TypesInfo.TypeOf(field.Type).(*types.Basic); pkg.TypesInfo.TypeOf(field.Type) == nil || isBasic && t.Kind() == types.Invalid {
			return field.Type
		}
	}
	return nil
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
			methods = append(methods, methodDecl(pkg, obj, fn.Name, fn.Type))
		}
	}
	return methods
}

// methodDecl returns the declaration of a method from its name and its type in the source.
func methodDecl(pkg *packages.Package, obj *types.Func, name *ast.Ident, ft *ast.FuncType) MethodDecl {
	sig := obj.Signature()
	var results []Param
	var resultImports [][]ImportReference
	if ft.Results != nil {
		results = paramsOf(pkg.Fset, ft.Results, func(i int) types.Type { return sig.Results().At(i).Type() })
		for _, field := range ft.Results.List {
			for range max(len(field.Names), 1) {
				resultImports = append(resultImports, collectImportsInNodes(pkg, field.Type))
			}
		}
	}
	return MethodDecl{
		Func:          obj,
		Pos:           pkg.Fset.PositionFor(name.Pos(), false),
		Params:        paramsOf(pkg.Fset, ft.Params, func(i int) types.Type { return sig.Params().At(i).Type() }),
		Results:       results,
		ParamImports:  collectImportsInNodes(pkg, ft.Params),
		ResultImports: resultImports,
	}
}

// receiverOf returns the named type of a method's receiver, behind a pointer too.
func receiverOf(method *types.Func) *types.TypeName {
	recv := method.Signature().Recv()
	if recv == nil {
		return nil // a declaration without a receiver name and type, which the type checker reports
	}
	t := types.Unalias(recv.Type())
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	named, ok := t.(*types.Named)
	if !ok {
		return nil
	}
	return named.Obj()
}

// embedsRuntimeType reports whether t is a struct or an interface that embeds the runtime's named type.
func embedsRuntimeType(t types.Type, name string) bool {
	switch u := t.Underlying().(type) {
	case *types.Struct:
		for f := range u.Fields() {
			if f.Embedded() && isRuntimeType(f.Type(), name) {
				return true
			}
		}
	case *types.Interface:
		for e := range u.EmbeddedTypes() {
			if isRuntimeType(e, name) {
				return true
			}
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
