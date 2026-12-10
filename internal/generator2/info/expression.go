package info

import (
	"slices"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/bilus/bennu/internal/generator2/info/internal/typecheck"
	xslices "github.com/bilus/bennu/pkg/slices"
)

// Expression describes an expression in a template, example:
//
//	<p>{ strings.ToUpper(c.Name) }</p>
type Expression struct {
	node    *parser.Expression
	typ     Type
	imports []ImportReference
}

func newExpression(node *parser.Expression, e typecheck.Expression) Expression {
	return Expression{node: node, typ: newType(e.Type), imports: xslices.Map(e.Imports, newImportReference)}
}

// untypedExpression describes an expression that the type check does not
// hold.
func untypedExpression(node *parser.Expression) Expression {
	return Expression{node: node, typ: nil, imports: nil}
}

// Node returns the expression in the templ file.
func (e Expression) Node() *parser.Expression {
	return e.node
}

// Type returns the expression's inferred type.
func (e Expression) Type() Type {
	return typeOrZero(e.typ)
}

// Imports returns the imports that the expression uses, sorted by path.
func (e Expression) Imports() []ImportReference {
	return slices.Clone(e.imports)
}

// zeroExpression is the result for an expression that the type check does not hold.
var zeroExpression Expression
