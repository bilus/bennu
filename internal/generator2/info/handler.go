package info

import (
	"go/ast"
	goparser "go/parser"
	"slices"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/bilus/bennu/internal/generator2/info/internal/typecheck"
)

// Ctx returns the template's Ctx parameter.
func (a HandlerAttribute) Ctx() Param {
	return a.ctx
}

// Receiver returns the template's parameter whose method handles the event.
func (a HandlerAttribute) Receiver() Param {
	return a.receiver
}

// Method returns the name of the handling method.
func (a HandlerAttribute) Method() string {
	return a.method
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

// newHandlerAttribute describes an event binding of a live template. It
// reports false for an expression that names no handler.
//
//	c.Inc, with the parameters lv bennu.Ctx and c *Counter
func newHandlerAttribute(defs *typecheck.Definitions, a *parser.ExpressionAttribute, t Template) (Attribute, bool) {
	return textHandlerAttribute(defs, a, t.decl.params)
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
	return HandlerAttribute{attributeNode: attributeNode{node: a}, ctx: params[0], receiver: params[1:][i], method: sel.Sel.Name, decl: methodDecl(defs, a)}, true
}
