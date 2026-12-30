package info

import (
	parser "github.com/a-h/templ/parser/v2"

	"github.com/bilus/bennu/internal/generator2/info/internal/typecheck"
)

// Attribute describes an attribute whose value is an expression.
type Attribute interface {
	// Node returns the attribute in the templ file.
	Node() *parser.ExpressionAttribute
	isAttribute()
}

// ExpressionAttribute is an attribute whose value is one checked expression.
type ExpressionAttribute interface {
	Attribute
	Expression() Expression
}

// HandlerAttribute binds an event to a method of a live template's parameter.
//
//	<button phx-click={ c.Inc }>
type HandlerAttribute struct {
	attributeNode
	ctx      Param
	receiver Param
	method   string
	decl     *FunctionDecl[Func] // nil when the expression names no declared method
	value    parser.Expression   // the method value, c.Inc of c.Inc(lv)
	field    *FieldReceiver      // nil for a handler of the state itself
}

// FieldReceiver is a handler's receiver that is a field of the state.
//
//	b.Left of b.Left.Inc
type FieldReceiver struct {
	path    Path
	expr    parser.Expression
	pointer bool
}

// Path returns the way from the state to the field.
func (r FieldReceiver) Path() Path {
	return r.path
}

// Expr returns the receiver as the template writes it.
func (r FieldReceiver) Expr() parser.Expression {
	return r.expr
}

// IsPointer reports whether the receiver's type is a pointer.
func (r FieldReceiver) IsPointer() bool {
	return r.pointer
}

// RejectedHandlerAttribute is an invalid event binding of a live template.
//
//	<button phx-click={ c.Count }>
type RejectedHandlerAttribute struct {
	attributeNode
	err error
}

// ValueAttribute holds a value that templ writes as escaped text.
//
//	<p title={ c.Title }>
type ValueAttribute struct {
	attributeNode
	expr Expression
}

// URLAttribute holds a value that templ's URL sanitizer reads first.
//
//	<a href={ c.Link }>
type URLAttribute struct {
	attributeNode
	expr Expression
}

// ClassAttribute holds a list of classes.
//
//	<p class={ "card", c.Class }>
type ClassAttribute struct {
	attributeNode
}

// StyleAttribute holds a list of style values.
//
//	<p style={ c.Style }>
type StyleAttribute struct {
	attributeNode
}

// ScriptAttribute holds a call of a templ script.
//
//	<button onclick={ greet(c.Name) }>
type ScriptAttribute struct {
	attributeNode
}

// Err returns the reason for the rejection, with the binding's position.
func (a RejectedHandlerAttribute) Err() error {
	return a.err
}

// Expression returns the checked expression of the value.
func (a ValueAttribute) Expression() Expression {
	return a.expr
}

// Expression returns the checked expression of the URL.
func (a URLAttribute) Expression() Expression {
	return a.expr
}

func (HandlerAttribute) isAttribute()         {}
func (RejectedHandlerAttribute) isAttribute() {}
func (ValueAttribute) isAttribute()           {}
func (URLAttribute) isAttribute()             {}
func (ClassAttribute) isAttribute()           {}
func (StyleAttribute) isAttribute()           {}
func (ScriptAttribute) isAttribute()          {}

// attributeNode gives each attribute type its node in the templ file.
type attributeNode struct {
	node *parser.ExpressionAttribute
}

// Node returns the attribute in the templ file.
func (n attributeNode) Node() *parser.ExpressionAttribute {
	return n.node
}

// attributes holds the attributes with an expression of a module's templ
// files.
type attributes struct {
	byAttribute map[*parser.ExpressionAttribute]Attribute
	handlers    map[*parser.HTMLTemplate][]HandlerAttribute // in the order of the markup
}

// collectAttributes returns the attributes of the files' templates, and the
// handlers of each live template.
func collectAttributes(files []TemplFile, decls *typecheck.Declarations, defs *typecheck.Definitions) attributes {
	found := attributes{
		byAttribute: map[*parser.ExpressionAttribute]Attribute{},
		handlers:    map[*parser.HTMLTemplate][]HandlerAttribute{},
	}
	for _, f := range files {
		for _, n := range f.file.Tree.Nodes {
			node, ok := n.(*parser.HTMLTemplate)
			if !ok {
				continue
			}
			t, live := liveTemplate(decls, node)
			for _, written := range typecheck.ExpressionAttributes(node.Children) {
				a := newAttribute(defs, written, t, live)
				found.byAttribute[written.Node] = a
				if h, ok := a.(HandlerAttribute); ok {
					found.handlers[node] = append(found.handlers[node], h)
				}
			}
		}
	}
	return found
}

// liveTemplate returns a live template, and false for a plain template or
// one without a checked declaration.
func liveTemplate(decls *typecheck.Declarations, node *parser.HTMLTemplate) (Template, bool) {
	decl, ok := decls.LookupFunctionDecl(node)
	if !ok {
		return zeroTemplate, false
	}
	templ, ok := newTemplDecl(decl)
	if !ok {
		return zeroTemplate, false
	}
	t := newTemplate(templ)
	return t, t.IsLive()
}

// newAttribute describes an attribute of a template, which may be live. An
// event binding of a live template is a handler when it names one; it
// holds a value otherwise, and always in a plain template.
func newAttribute(defs *typecheck.Definitions, written typecheck.ExpressionAttribute, t Template, live bool) Attribute {
	a := written.Node
	// ParseDeclarations has reported a name that bennu refuses.
	kind, _ := typecheck.KindOfAttribute(written.Element, a)
	switch kind {
	case typecheck.EventAttribute:
		if !live {
			break
		}
		if h, ok := newHandlerAttribute(defs, a, t); ok {
			return h
		}
		return ValueAttribute{attributeNode: attributeNode{node: a}, expr: checkedExpression(defs, a)}
	case typecheck.URLAttribute:
		return URLAttribute{attributeNode: attributeNode{node: a}, expr: checkedExpression(defs, a)}
	case typecheck.ClassAttribute:
		return ClassAttribute{attributeNode: attributeNode{node: a}}
	case typecheck.StyleAttribute:
		return StyleAttribute{attributeNode: attributeNode{node: a}}
	case typecheck.ScriptAttribute:
		return ScriptAttribute{attributeNode: attributeNode{node: a}}
	case typecheck.ValueAttribute:
	}
	return ValueAttribute{attributeNode: attributeNode{node: a}, expr: checkedExpression(defs, a)}
}

// checkedExpression returns the attribute's expression as the type check
// knows it, and a zero Expression for one that it does not hold.
func checkedExpression(defs *typecheck.Definitions, a *parser.ExpressionAttribute) Expression {
	checked, ok := defs.LookupExpression(&a.Expression)
	if !ok {
		return untypedExpression(&a.Expression)
	}
	return newExpression(&a.Expression, checked)
}
