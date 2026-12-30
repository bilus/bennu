package info

import (
	"fmt"
	"go/ast"
	goparser "go/parser"
	"slices"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/bilus/bennu/internal/generator2/info/internal/typecheck"
	"github.com/bilus/bennu/internal/generator2/internal/generr"
)

// Ctx returns the template's Ctx parameter.
func (a HandlerAttribute) Ctx() Param {
	return a.ctx
}

// Receiver returns the parameter of the dispatch table that holds the
// method: the template's state, or a pointer to the field's type.
//
//	b.Left.Inc, with Left Cell    c *Cell
func (a HandlerAttribute) Receiver() Param {
	return a.receiver
}

// Field returns the receiver of a handler of a field of the state. It
// reports false for a handler of the state itself.
func (a HandlerAttribute) Field() (FieldReceiver, bool) {
	if a.field == nil {
		var zero FieldReceiver
		return zero, false
	}
	return *a.field, true
}

// Method returns the name of the handling method.
func (a HandlerAttribute) Method() string {
	return a.method
}

// MethodValue returns the method value with its position in the templ file.
//
//	c.Inc(lv)    c.Inc
func (a HandlerAttribute) MethodValue() parser.Expression {
	return a.value
}

// ValueParams returns the parameters after the Ctx, or none without a
// known declaration.
//
//	func (c *Counter) Add(lv bennu.Ctx, n int)    n int
func (a HandlerAttribute) ValueParams() []Param {
	if a.decl == nil || len(a.decl.Params()) == 0 {
		return nil
	}
	return a.decl.Params()[1:]
}

// Decl returns the handling method's declaration. It reports false for a
// handler that names no declared method, such as a field of a function type.
func (a HandlerAttribute) Decl() (FunctionDecl[Func], bool) {
	if a.decl == nil {
		var zero FunctionDecl[Func]
		return zero, false
	}
	return *a.decl, true
}

// methodDecl returns the declaration of the method that a handler
// attribute names, or nil when the type check knows none.
func methodDecl(defs *typecheck.Definitions, a *parser.ExpressionAttribute) *FunctionDecl[Func] {
	checked, ok := defs.LookupExpression(&a.Expression)
	if !ok || checked.Func == nil {
		return nil
	}
	decl, ok := newFuncDecl(*checked.Func)
	if !ok {
		return nil
	}
	return &decl
}

// newHandlerAttribute describes an event binding of a live template: a
// handler, or a rejected handler with the reason. It reports false for an
// expression outside the type check that has no form param.Method.
//
//	c.Inc and c.Inc(lv), with the parameters lv bennu.Ctx and c *Counter
func newHandlerAttribute(defs *typecheck.Definitions, a *parser.ExpressionAttribute, t Template) (Attribute, bool) {
	ctx, named := t.Ctx()
	checked, ok := defs.LookupExpression(&a.Expression)
	if !ok {
		if !named {
			return nil, false
		}
		// TODO(bilus): Remove when the type check holds every template body.
		return textHandlerAttribute(defs, a, t.decl.params)
	}
	method, call := checked.MethodValue, checked.MethodCall
	if call != nil {
		method = &call.Method
	}
	if err := handlerError(method, call, t, a.Expression); err != nil {
		return RejectedHandlerAttribute{attributeNode: attributeNode{node: a}, err: err}, true
	}
	state, _ := t.State()
	handler := HandlerAttribute{attributeNode: attributeNode{node: a}, ctx: ctx, receiver: state, method: method.Name(), decl: methodDecl(defs, a), value: method.Expr, field: nil}
	if method.Receiver.IsFieldOf(state.Name()) {
		receiver, ok := method.Receiver.PointerParam()
		if !ok {
			err := generr.NewSyntaxError(a.Expression.Range.From, "%s must have a named type of the template's package, or a pointer to one", method.Receiver.Expr.Value)
			return RejectedHandlerAttribute{attributeNode: attributeNode{node: a}, err: err}, true
		}
		var steps []Step
		for _, name := range method.Receiver.FieldNames() {
			steps = append(steps, NewFieldStep(name))
		}
		_, pointer := method.Receiver.Type.Elem()
		// The dispatch table of the field's type holds the method.
		handler.receiver = newParam(receiver)
		handler.field = &FieldReceiver{path: NewPath(steps...), expr: method.Receiver.Expr, pointer: pointer}
	}
	return handler, true
}

// handlerError returns the reason why a live template's event binding
// names no handler, at the expression, and nil for a handler.
//
//	r.Inc in templ pair(lv bennu.Ctx, l *Left, r *Right)    r.Inc must have the state l as its receiver
func handlerError(method *typecheck.MethodValue, call *typecheck.MethodCall, t Template, e parser.Expression) error {
	name := e.Value
	if method != nil {
		name = method.Expr.Value
	}
	ctx, named := t.Ctx()
	state, hasState := t.State()
	switch {
	case !named:
		return generr.NewSyntaxError(e.Range.From, "%s needs the Ctx of %s, which has no name", name, t.decl.Name())
	case !hasState:
		return generr.NewSyntaxError(e.Range.From, "%s has no state: %s", t.decl.Name(), missingState(t))
	case method == nil:
		return generr.NewSyntaxError(e.Range.From, "%s is not a method", name)
	case !method.Receiver.IsParam(state.Name()) && !method.Receiver.IsFieldOf(state.Name()):
		return eventHandlerReceiverErr(e, name, state, method.Receiver)
	case method.IsVariadic():
		return generr.NewSyntaxError(e.Range.From, "%s has a variadic parameter", name)
	case call != nil && (len(call.Args) == 0 || !call.Args[0].IsParam(ctx.Name())):
		return generr.NewSyntaxError(e.Range.From, "the first argument of %s must be %s", name, ctx.Name())
	case call != nil && len(call.Args) > 1:
		// TODO(bilus): Add support for a handler's arguments after the Ctx.
		return generr.NewSyntaxError(e.Range.From, "handler arguments after the Ctx are not supported")
	}
	return nil
}

// eventHandlerReceiverErr returns an error for a receiver other than the
// state parameter. The message includes any known cause.
//
//	other.Inc with global other and state c    other.Inc must have the state c as its receiver
func eventHandlerReceiverErr(e parser.Expression, name string, state Param, r typecheck.Expression) error {
	if cause := eventHandlerReceiverCause(r, state); cause != nil {
		return generr.NewSyntaxError(e.Range.From, "%s must have the state %s as its receiver: %w", name, state.Name(), cause)
	}
	return generr.NewSyntaxError(e.Range.From, "%s must have the state %s as its receiver", name, state.Name())
}

// eventHandlerReceiverCause returns an error when the receiver starts at
// a local variable that hides the state parameter. Otherwise it returns nil.
//
//	c.Inc after {{ c := &c.Other }}    a local variable hides c here
func eventHandlerReceiverCause(r typecheck.Expression, state Param) error {
	if r.IsLocal(state.Name()) {
		return fmt.Errorf("a local variable hides %s here", state.Name())
	}
	return nil
}

// missingState returns the reason why a live template with a named Ctx has
// no state.
//
//	templ page(lv bennu.Ctx, n int)    n, its parameter after the Ctx, is no pointer
func missingState(t Template) string {
	if len(t.decl.params) < 2 {
		return "no parameter follows the Ctx"
	}
	after := t.decl.params[1]
	if !isName(after.name) {
		return "its parameter after the Ctx has no name"
	}
	return after.name + ", its parameter after the Ctx, is no pointer"
}

// textHandlerAttribute describes an event binding written as a method of
// one of a live template's parameters after the Ctx, read from its text.
// It reports false for an expression of any other form, and for a
// template whose Ctx has no name.
//
//	c.Inc, with the parameters lv bennu.Ctx and c *Counter
func textHandlerAttribute(defs *typecheck.Definitions, a *parser.ExpressionAttribute, params []Param) (Attribute, bool) {
	parsed, err := goparser.ParseExpr(a.Expression.Value)
	if err != nil {
		return nil, false
	}
	sel, ok := parsed.(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}
	name, ok := sel.X.(*ast.Ident)
	if !ok || len(params) == 0 || params[0].name == "" {
		return nil, false
	}
	i := slices.IndexFunc(params[1:], func(p Param) bool { return p.name == name.Name })
	if i < 0 {
		return nil, false
	}
	return HandlerAttribute{attributeNode: attributeNode{node: a}, ctx: params[0], receiver: params[1:][i], method: sel.Sel.Name, decl: methodDecl(defs, a), value: a.Expression, field: nil}, true
}
