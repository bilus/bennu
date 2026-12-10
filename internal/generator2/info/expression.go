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
	typ     Type
	imports []ImportReference
}

// WrittenText is a text expression in a templ file, with its checked
// expression. Checked is zero for a text without a type.
type WrittenText struct {
	Node    *parser.Expression
	Checked Expression
}

func newExpression(e typecheck.Expression) Expression {
	return Expression{typ: newType(e.Type), imports: xslices.Map(e.Imports, newImportReference)}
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
