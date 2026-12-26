package info

import (
	"errors"
	"go/types"
	"slices"

	"github.com/bilus/bennu/internal/generator2/info/internal/typecheck"
	"github.com/bilus/bennu/internal/generator2/internal/generr"
	xslices "github.com/bilus/bennu/pkg/slices"
)

// Actor tells the proxy generator which Ref type a struct marked with bennu.Actor needs.
type Actor struct {
	decl typecheck.ActorDecl
}

// ActorHandler tells the proxy generator how a Ref method reaches one handler of an actor.
type ActorHandler struct {
	decl typecheck.MethodDecl
}

// LoadActors returns the actors that the packages under an absolute directory declare, in source order.
// It returns an error for a handler with a signature that the runtime refuses.
func LoadActors(dir string) ([]Actor, error) {
	decls, err := typecheck.FindActors(dir)
	if err != nil {
		return nil, err //nolint:wrapcheck // typecheck's error names its place
	}
	actors := xslices.Map(decls, func(d typecheck.ActorDecl) Actor { return Actor{decl: d} })
	if err := errors.Join(xslices.Map(actors, Actor.check)...); err != nil {
		return nil, err
	}
	return actors, nil
}

// Name returns the name of the actor's struct type.
func (a Actor) Name() string {
	if a.decl.Type == nil {
		return ""
	}
	return a.decl.Type.Name()
}

// PackageName returns the name of the package that declares the actor.
func (a Actor) PackageName() string {
	if a.decl.Type == nil {
		return ""
	}
	return a.decl.Type.Pkg().Name()
}

// Path returns the path of the Go file that declares the actor.
func (a Actor) Path() string {
	return a.decl.Pos.Filename
}

// Handlers returns the actor's handlers in source order: its exported methods with a Ctx first.
func (a Actor) Handlers() []ActorHandler {
	var handlers []ActorHandler
	for _, m := range a.decl.Methods {
		if len(m.Params) > 0 && typecheck.IsRuntimeCtx(m.Params[0].Type.Type) {
			handlers = append(handlers, ActorHandler{decl: m})
		}
	}
	return handlers
}

// Name returns the handler's method name.
func (h ActorHandler) Name() string {
	if h.decl.Func == nil {
		return ""
	}
	return h.decl.Func.Name()
}

// Ctx returns the handler's first parameter.
func (h ActorHandler) Ctx() Param {
	if len(h.decl.Params) == 0 {
		return zeroParam
	}
	return newParam(h.decl.Params[0])
}

// Args returns the parameters after the Ctx.
func (h ActorHandler) Args() []Param {
	if len(h.decl.Params) == 0 {
		return nil
	}
	return xslices.Map(h.decl.Params[1:], newParam)
}

// IsQueued reports a handler without a result, whose caller does not wait.
func (h ActorHandler) IsQueued() bool {
	return len(h.decl.Results) == 0
}

// Reply returns the type of the handler's reply (false for a handler that returns an error alone or nothing).
func (h ActorHandler) Reply() (Type, bool) {
	if len(h.decl.Results) != 2 {
		return zeroNonPointer, false
	}
	return newType(h.decl.Results[0].Type), true
}

// Imports returns the imports that the handler's parameters and its reply name.
func (h ActorHandler) Imports() []ImportReference {
	imports := h.decl.ParamImports
	if len(h.decl.Results) == 2 && len(h.decl.ResultImports) == 2 {
		imports = slices.Concat(imports, h.decl.ResultImports[0])
	}
	return xslices.Map(imports, newImportReference)
}

// check returns an error for an actor that the proxy generator cannot write a Ref type for.
func (a Actor) check() error {
	name := a.Name()
	var errs []error
	if named, ok := a.decl.Type.Type().(*types.Named); ok && named.TypeParams().Len() > 0 {
		// TODO(bilus): Write a Ref type with the actor's type parameters.
		errs = append(errs, generr.NewGoError(a.decl.Pos, "the actor %s has type parameters, which is not supported", name))
	}
	for _, h := range a.Handlers() {
		errs = append(errs, h.check(name))
	}
	declared := map[string]bool{}
	for _, m := range a.decl.Methods {
		declared[m.Func.Name()] = true
	}
	for m := range types.NewMethodSet(types.NewPointer(a.decl.Type.Type())).Methods() {
		sig, ok := m.Type().(*types.Signature)
		if !ok || declared[m.Obj().Name()] || !m.Obj().Exported() {
			continue
		}
		if sig.Params().Len() > 0 && typecheck.IsRuntimeCtx(sig.Params().At(0).Type()) {
			// TODO(bilus): Write a Ref method for a handler of an embedded type.
			errs = append(errs, generr.NewGoError(a.decl.Pos, "the actor %s gets the handler %s from an embedded type, which is not supported", name, m.Obj().Name()))
		}
	}
	return errors.Join(errs...)
}

// check returns an error for a signature that the runtime refuses at registration.
func (h ActorHandler) check(actor string) error {
	results := h.decl.Results
	switch {
	case h.decl.Func.Signature().TypeParams().Len() > 0:
		// TODO(bilus): Write a Ref method with the handler's type parameters.
		return generr.NewGoError(h.decl.Pos, "the handler %s of %s has type parameters, which is not supported", h.Name(), actor)
	case h.Name() == "Key":
		return generr.NewGoError(h.decl.Pos, "the handler Key of %s has the name of the field Key of %sRef", actor, actor)
	case h.decl.Func.Signature().Variadic():
		return generr.NewGoError(h.decl.Pos, "the handler %s of %s has a variadic parameter", h.Name(), actor)
	case len(results) > 2, len(results) > 0 && !isError(results[len(results)-1].Type.Type):
		return generr.NewGoError(h.decl.Pos, "the handler %s of %s must return (R, error), error or nothing", h.Name(), actor)
	}
	return nil
}

// isError reports whether t is the built-in error type.
func isError(t types.Type) bool {
	return types.Identical(t, types.Universe.Lookup("error").Type())
}
