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

// Expression returns the checked expression of the value.
func (a ValueAttribute) Expression() Expression {
	return a.expr
}

// Expression returns the checked expression of the URL.
func (a URLAttribute) Expression() Expression {
	return a.expr
}

func (HandlerAttribute) isAttribute() {}
func (ValueAttribute) isAttribute()   {}
func (URLAttribute) isAttribute()     {}
func (ClassAttribute) isAttribute()   {}
func (StyleAttribute) isAttribute()   {}
func (ScriptAttribute) isAttribute()  {}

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
			params := liveParams(decls, node)
			for _, written := range typecheck.ExpressionAttributes(node.Children) {
				a := newAttribute(defs, written, params)
				found.byAttribute[written.Attribute] = a
				if h, ok := a.(HandlerAttribute); ok {
					found.handlers[node] = append(found.handlers[node], h)
				}
			}
		}
	}
	return found
}

// liveParams returns the parameters of a live template, and nil for a plain
// template or one without a checked declaration.
func liveParams(decls *typecheck.Declarations, node *parser.HTMLTemplate) []Param {
	decl, ok := decls.LookupFunctionDecl(node)
	if !ok {
		return nil
	}
	templ, ok := newTemplDecl(decl)
	if !ok {
		return nil
	}
	t := newTemplate(templ)
	if !t.IsLive() {
		return nil
	}
	return t.decl.params
}

// newAttribute describes an attribute of a template with the given
// parameters of a live template. An event binding is a handler only when
// it names a member of one of those parameters; it holds a value
// otherwise, such as phx-click={ c.Label() }.
func newAttribute(defs *typecheck.Definitions, written typecheck.ElementAttribute, liveParams []Param) Attribute {
	a := written.Attribute
	// ParseDeclarations has reported a name that bennu refuses.
	kind, _ := typecheck.KindOfAttribute(written.Element, a)
	switch kind {
	case typecheck.EventAttribute:
		if h, ok := newHandlerAttribute(defs, a, liveParams); ok {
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
