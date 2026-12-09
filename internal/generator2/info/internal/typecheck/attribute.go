package typecheck

import (
	"fmt"
	"strings"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/bilus/bennu/internal/phoenix"
)

// AttributeKind is how templ writes an attribute whose value is an expression.
type AttributeKind int

const (
	// ValueAttribute holds escaped text between quotes.
	ValueAttribute AttributeKind = iota
	// EventAttribute has the name of one of the client's event bindings.
	EventAttribute
	// URLAttribute holds a value that templ's URL sanitizer reads first.
	URLAttribute
	// ClassAttribute holds a list of classes.
	ClassAttribute
	// StyleAttribute holds a list of style values.
	StyleAttribute
	// ScriptAttribute holds a call of a templ script.
	ScriptAttribute
)

// KindOfAttribute returns the kind of an attribute of the element. It
// returns an error for a phx- name that bennu refuses.
//
//	<button phx-click={ c.Inc }>       EventAttribute
//	<button phx-value-id={ c.ID }>     ValueAttribute
//	<a href={ c.Link }>                URLAttribute
//	<img src={ c.Picture }>            ValueAttribute
//	<button phx-clck={ c.Inc }>        an error
func KindOfAttribute(el *parser.Element, a *parser.ExpressionAttribute) (AttributeKind, error) {
	key := a.Key.String()
	// The client reads the text of every binding that holds no event.
	switch phoenix.KindOfBinding(key) {
	case phoenix.EventBinding:
		return EventAttribute, nil
	case phoenix.ParamBinding, phoenix.OptionBinding:
		return ValueAttribute, nil
	case phoenix.CommandBinding:
		// TODO(bilus): Add support for JS commands.
		return ValueAttribute, fmt.Errorf("the attribute %s is not supported", key)
	case phoenix.UnknownBinding:
		return ValueAttribute, fmt.Errorf("the attribute %s is not a LiveView binding", key)
	case phoenix.NoBinding:
	}
	switch {
	case key == "class":
		return ClassAttribute, nil
	case key == "style":
		return StyleAttribute, nil
	case strings.HasPrefix(key, "on"), strings.HasPrefix(key, "hx-on:"):
		return ScriptAttribute, nil
	case isURLAttribute(el.Name, key):
		return URLAttribute, nil
	}
	return ValueAttribute, nil
}

// isURLAttribute reports whether templ passes the attribute's value through
// its URL sanitizer. The list is templ's own.
func isURLAttribute(element, key string) bool {
	switch element {
	case "a", "link":
		return key == "href"
	case "form":
		return key == "action"
	case "object":
		return key == "data"
	}
	return false
}

// elementAttribute is an attribute with an expression, and its element.
type elementAttribute struct {
	element   *parser.Element
	attribute *parser.ExpressionAttribute
}

// expressionAttributes returns the attributes with an expression among the
// nodes and the elements below them, in the order of the markup. It reads
// the branches of an if and of a conditional attribute.
//
//	<p title={ a } if ok { lang={ b } }>    title, lang
func expressionAttributes(nodes []parser.Node) []elementAttribute {
	var found []elementAttribute
	for _, n := range nodes {
		switch n := n.(type) {
		case *parser.Element:
			found = append(found, attributesOf(n, n.Attributes)...)
			found = append(found, expressionAttributes(n.Children)...)
		case *parser.IfExpression:
			found = append(found, expressionAttributes(n.Then)...)
			for _, elseIf := range n.ElseIfs {
				found = append(found, expressionAttributes(elseIf.Then)...)
			}
			found = append(found, expressionAttributes(n.Else)...)
		}
	}
	return found
}

// attributesOf returns the attributes with an expression among an element's
// attributes, those inside a conditional attribute included.
func attributesOf(el *parser.Element, attrs []parser.Attribute) []elementAttribute {
	var found []elementAttribute
	for _, a := range attrs {
		switch a := a.(type) {
		case *parser.ExpressionAttribute:
			found = append(found, elementAttribute{element: el, attribute: a})
		case *parser.ConditionalAttribute:
			found = append(found, attributesOf(el, a.Then)...)
			found = append(found, attributesOf(el, a.Else)...)
		}
	}
	return found
}
