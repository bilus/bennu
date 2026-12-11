package typecheck

import (
	"slices"

	parser "github.com/a-h/templ/parser/v2"
)

// TextExpressions returns the text expressions of the nodes and of every
// node nested in them, in markup order.
//
//	<p>{ a }</p>
//	if ok {
//		<div><b>{ b }</b></div>
//	}
//
// For these nodes it returns a and b.
func TextExpressions(nodes []parser.Node) []*parser.Expression {
	var found []*parser.Expression
	for _, n := range nodes {
		if text, ok := n.(*parser.StringExpression); ok {
			found = append(found, &text.Expression)
		}
		found = append(found, TextExpressions(nodesBelow(n))...)
	}
	return found
}

// nodesBelow returns the nodes one level below a node, in the order of the
// markup: the children of an element or of a call, the nodes of a for, or
// the nodes of every branch of an if or case of a switch. It leaves the
// deeper levels to its callers, which call themselves on each node that it
// returns.
func nodesBelow(n parser.Node) []parser.Node {
	switch n := n.(type) {
	case *parser.Element:
		return n.Children
	case *parser.TemplElementExpression:
		return n.Children
	case *parser.ForExpression:
		return n.Children
	case *parser.IfExpression:
		below := slices.Clone(n.Then)
		for _, elseIf := range n.ElseIfs {
			below = append(below, elseIf.Then...)
		}
		return append(below, n.Else...)
	case *parser.SwitchExpression:
		var below []parser.Node
		for _, c := range n.Cases {
			below = append(below, c.Children...)
		}
		return below
	}
	return nil
}
