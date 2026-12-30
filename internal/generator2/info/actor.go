package info

import (
	"errors"
	"go/types"
	"reflect"
	"slices"
	"strings"

	"github.com/bilus/bennu/internal/actor"
	"github.com/bilus/bennu/internal/generator2/info/internal/typecheck"
	"github.com/bilus/bennu/internal/generator2/internal/generr"
	"github.com/bilus/bennu/internal/livectx"
	xslices "github.com/bilus/bennu/pkg/slices"
)

// RefPIDField is the name of a Ref's field for the actor's process.
const RefPIDField = "PID"

// RefMethod is the name of the generated method of an actor that returns its own Ref.
const RefMethod = "Ref"

// RefersToMethod is the name of the generated method that ties a Ref to its actor type.
const RefersToMethod = "RefersTo"

// castPrefix starts the name of a Ref method that queues a handler without a result.
const castPrefix = "Cast"

// Actor tells the proxy generator which Ref type a struct marked with bennu.Actor needs.
type Actor struct {
	decl typecheck.ActorDecl
}

// Topic tells the proxy generator which Topic type an interface marked with bennu.Topic needs.
type Topic struct {
	decl typecheck.TopicDecl
}

// ActorHandler tells the proxy generator how a proxy's method reaches one handler of an actor or of a topic's subscribers.
type ActorHandler struct {
	decl typecheck.MethodDecl
}

// LoadActorsAndTopics returns the actors and topics that the packages under an absolute directory declare, in source order.
// It returns an error for a handler with a signature that the runtime refuses.
func LoadActorsAndTopics(dir string) ([]Actor, []Topic, error) {
	actorDecls, topicDecls, err := typecheck.FindActorsAndTopics(dir)
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // typecheck's error names its place
	}
	actors := xslices.Map(actorDecls, func(d typecheck.ActorDecl) Actor { return Actor{decl: d} })
	topics := xslices.Map(topicDecls, func(d typecheck.TopicDecl) Topic { return Topic{decl: d} })
	if err := errors.Join(append(xslices.Map(actors, Actor.check), xslices.Map(topics, Topic.check)...)...); err != nil {
		return nil, nil, err
	}
	return actors, topics, nil
}

// Name returns the name of the actor's struct type.
func (a Actor) Name() string {
	if a.decl.Type == nil {
		return ""
	}
	return a.decl.Type.Name()
}

// RefName returns the name of the generated type that addresses the actor.
func (a Actor) RefName() string {
	return a.Name() + "Ref"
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
	return handlersAmong(a.decl.Methods)
}

// Name returns the name of the topic's interface type.
func (t Topic) Name() string {
	if t.decl.Type == nil {
		return ""
	}
	return t.decl.Type.Name()
}

// ProxyName returns the name of the generated type that addresses the topic.
func (t Topic) ProxyName() string {
	return t.Name() + "Topic"
}

// PackageName returns the name of the package that declares the topic.
func (t Topic) PackageName() string {
	if t.decl.Type == nil {
		return ""
	}
	return t.decl.Type.Pkg().Name()
}

// Path returns the path of the Go file that declares the topic.
func (t Topic) Path() string {
	return t.decl.Pos.Filename
}

// Handlers returns the methods that a subscriber handles, in source order: the exported ones with a Ctx first.
func (t Topic) Handlers() []ActorHandler {
	return handlersAmong(t.decl.Methods)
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

// CastName returns the name of the Ref method that queues the handler (false for a handler with a result).
func (h ActorHandler) CastName() (string, bool) {
	if len(h.decl.Results) > 0 {
		return "", false
	}
	return castPrefix + h.Name(), true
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
	casts := map[string]string{} // the handler behind each generated Cast method
	for _, h := range a.Handlers() {
		if cast, ok := h.CastName(); ok {
			casts[cast] = h.Name()
		}
	}
	for _, h := range a.Handlers() {
		errs = append(errs, h.check(name, a.RefName()))
		if queued, ok := casts[h.Name()]; ok {
			errs = append(errs, generr.NewGoError(h.decl.Pos, "the handler %s of %s conflicts with the method that %s generates for %s", h.Name(), name, a.RefName(), queued))
		}
	}
	declared := map[string]bool{}
	for _, m := range a.decl.Methods {
		declared[m.Func.Name()] = true
		// NOTE: The suffix repeats that of emit.ProxyPath; the proxy file of an earlier run holds the generated method.
		if m.Func.Name() == RefMethod && !strings.HasSuffix(m.Pos.Filename, "_proxy.go") {
			errs = append(errs, generr.NewGoError(m.Pos, "the %s method of %s conflicts with the generated method of that name", RefMethod, name))
		}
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
func (h ActorHandler) check(actor, ref string) error {
	results := h.decl.Results
	switch {
	case h.decl.Func.Signature().TypeParams().Len() > 0:
		// TODO(bilus): Write a Ref method with the handler's type parameters.
		return generr.NewGoError(h.decl.Pos, "the handler %s of %s has type parameters, which is not supported", h.Name(), actor)
	case h.Name() == RefPIDField:
		return generr.NewGoError(h.decl.Pos, "the %s method of %s conflicts with the generated field of %s", RefPIDField, actor, ref)
	case h.Name() == RefersToMethod:
		return generr.NewGoError(h.decl.Pos, "the handler %s of %s conflicts with the generated method of %s", RefersToMethod, actor, ref)
	case h.decl.Func.Signature().Variadic():
		return generr.NewGoError(h.decl.Pos, "the handler %s of %s has a variadic parameter", h.Name(), actor)
	case len(results) > 2, len(results) > 0 && !isError(results[len(results)-1].Type.Type):
		return generr.NewGoError(h.decl.Pos, "the handler %s of %s must return (R, error), error or nothing", h.Name(), actor)
	}
	return nil
}

// check returns an error for a topic that the proxy generator cannot write a Topic type for.
func (t Topic) check() error {
	name := t.Name()
	var errs []error
	if named, ok := t.decl.Type.Type().(*types.Named); ok && named.TypeParams().Len() > 0 {
		// TODO(bilus): Write a Topic type with the interface's type parameters.
		errs = append(errs, generr.NewGoError(t.decl.Pos, "the topic %s has type parameters, which is not supported", name))
	}
	if iface, ok := t.decl.Type.Type().Underlying().(*types.Interface); ok && iface.NumMethods() > iface.NumExplicitMethods() {
		// TODO(bilus): Write a Topic method for a method of an embedded interface.
		errs = append(errs, generr.NewGoError(t.decl.Pos, "the topic %s gets a method from an embedded interface, which is not supported", name))
	}
	handlers := t.Handlers()
	if len(handlers) == 0 {
		errs = append(errs, generr.NewGoError(t.decl.Pos, "the topic %s has no method with a Ctx first", name))
	}
	for _, h := range handlers {
		switch {
		case len(h.decl.Results) > 0:
			errs = append(errs, generr.NewGoError(h.decl.Pos, "topic method %s has a result", h.Name()))
		case h.decl.Func.Signature().Variadic():
			errs = append(errs, generr.NewGoError(h.decl.Pos, "topic method %s has a variadic parameter", h.Name()))
		case h.Name() == "Name", h.Name() == "Subscribe":
			errs = append(errs, generr.NewGoError(h.decl.Pos, "topic method %s has the name of a member of %s", h.Name(), t.ProxyName()))
		}
	}
	return errors.Join(errs...)
}

// handlersAmong returns the methods with a Ctx first.
// It leaves out a method with the name of a callback of actor.Actor, since the runtime calls that one itself.
func handlersAmong(methods []typecheck.MethodDecl) []ActorHandler {
	var handlers []ActorHandler
	for _, m := range methods {
		if !isActorCallback(m.Func.Name()) && len(m.Params) > 0 && typecheck.IsRuntimeCtx(m.Params[0].Type.Type) {
			handlers = append(handlers, ActorHandler{decl: m})
		}
	}
	return handlers
}

// isActorCallback reports whether actor.Actor declares a method of the name that takes a Ctx.
func isActorCallback(name string) bool {
	m, ok := reflect.TypeFor[actor.Actor]().MethodByName(name)
	// The receiver comes first, so a callback has its Ctx second.
	return ok && m.Type.NumIn() > 1 && m.Type.In(1) == reflect.TypeFor[livectx.Ctx]()
}

// isError reports whether t is the built-in error type.
func isError(t types.Type) bool {
	return types.Identical(t, types.Universe.Lookup("error").Type())
}

// NOTE: RefPIDField repeats the name of the method of actor.HasActor; a rename of one alone panics here.
func init() {
	if _, ok := reflect.TypeFor[actor.HasActor]().MethodByName(RefPIDField); !ok {
		panic("info: actor.HasActor has no method " + RefPIDField + ", the name of a Ref's field")
	}
}
