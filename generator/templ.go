// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package generator

import (
	"errors"
	"fmt"
	"path"
	"reflect"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
	"github.com/bilus/live-templ/gosrc"
	"github.com/bilus/live-templ/live"
)

type liveTempl struct {
	name    string
	params  []gosrc.Param
	statics []string
	slots   []slot
	sources []sourceElement
}

func parseLiveTemplate(t *parser.HTMLTemplate) (templ liveTempl, err error) {
	name, list, ok := strings.Cut(t.Expression.Value, "(")
	if !ok {
		return templ, fmt.Errorf("template %q: no parameter list", t.Expression.Value)
	}
	templ.name = name
	if templ.params, err = gosrc.ParseParams(strings.TrimSuffix(list, ")")); err != nil {
		return templ, fmt.Errorf("template %s: %w", name, err)
	}
	if !leadsWithCtx(templ.params) {
		return templ, fmt.Errorf("template %s: the first parameter must be live.Ctx", name)
	}
	var m markupParser
	if err := m.parse(t.Children, nil); err != nil {
		return templ, fmt.Errorf("template %s: %w", templ.name, err)
	}
	templ.statics, templ.slots, templ.sources = m.done()

	return templ, nil
}

// slot is an expression the template renders, and its position in the
// template, which a line directive gives the compiler.
type slot struct {
	expr      string
	line, col int
}

// newSlot is the slot for an expression at a templ parser position, which
// counts from zero where the compiler counts from one.
func newSlot(expr string, at parser.Position) slot {
	return slot{expr: expr, line: int(at.Line) + 1, col: int(at.Col) + 1}
}

// ctxType is live.Ctx.
var ctxType = gosrc.TypeRef{
	Text: fmt.Sprintf("%s.%s", livePkgName, ctxTypeName),
	Pkg:  livePkgName,
	Name: ctxTypeName,
}

var (
	livePkgName = path.Base(reflect.TypeOf(live.App{}).PkgPath())
	ctxTypeName = reflect.TypeOf(live.Ctx{}).Name()
)

// leadsWithCtx reports whether a parameter list starts with a live.Ctx,
// which every template's must: the tree rendering function takes the
// template's parameters as its own, and the first is the live page's Ctx.
func leadsWithCtx(params []gosrc.Param) bool {
	return len(params) > 0 && params[0].Type == ctxType
}

// markupParser parses template markup to collect its statics, the Go
// expressions between them, and the source elements: the elements with
// live.On calls, each with its handlers and its phx-value attributes. Writing to it appends
// to the static under construction; opening a slot closes that static and
// starts the next.
type markupParser struct {
	statics []string
	slots   []slot
	sources []sourceElement
	cur     strings.Builder
}

func (mp *markupParser) write(s string) { mp.cur.WriteString(s) }

// openSlot opens a slot for the expression at a position in the template
// and returns the slot's index.
func (mp *markupParser) openSlot(expr string, at parser.Position) int {
	mp.statics = append(mp.statics, mp.cur.String())
	mp.cur.Reset()
	mp.slots = append(mp.slots, newSlot(expr, at))
	return len(mp.slots) - 1
}

// done closes the last static. A template with n slots has n+1 statics,
// which is what tree.New counts on.
func (mp *markupParser) done() ([]string, []slot, []sourceElement) {
	return append(mp.statics, mp.cur.String()), mp.slots, mp.sources
}

// parse appends the markup of nodes to m, and refuses a node it does not
// know how to write.
func (mp *markupParser) parse(nodes []parser.Node, next parser.Node) error {
	for i, n := range nodes {
		after := next
		if i+1 < len(nodes) {
			after = nodes[i+1]
		}
		switch n := n.(type) {
		case *parser.Element:
			mp.write("<" + n.Name)
			el, err := mp.writeAttrs(n)
			if err != nil {
				return err
			}
			if len(el.targets) > 0 {
				mp.sources = append(mp.sources, el)
			}
			mp.write(">")
			if n.IsVoidElement() {
				break // void elements have no closing tag, and templ writes none
			}
			if err := mp.parse(n.Children, nil); err != nil {
				return err
			}
			mp.write("</" + n.Name + ">")
		case *parser.Text:
			mp.write(n.Value)
		case *parser.StringExpression:
			mp.openSlot(n.Expression.Value, n.Expression.Range.From)
		case *parser.Whitespace:
			continue
		default:
			return fmt.Errorf("%T is not supported yet", n)
		}
		mp.writeTrailingSpace(n, after)
	}
	return nil
}

// writeTrailingSpace writes the one space templ writes here, which it does
// only between two nodes that both render inline.
func (mp *markupParser) writeTrailingSpace(n, after parser.Node) {
	if !inlineOrText(n) || !inlineOrText(after) {
		return
	}
	if w, ok := n.(parser.WhitespaceTrailer); ok && w.Trailing() != parser.SpaceNone {
		mp.write(" ")
	}
}

// inlineOrText reports whether a node renders without whitespace around it,
// which is templ's test for whether the space between two nodes survives.
func inlineOrText(n parser.Node) bool {
	switch n := n.(type) {
	case *parser.Element:
		return !n.IsBlockElement()
	case *parser.Text, *parser.StringExpression:
		return true
	}
	return false
}

// writeAttrs writes an element's attributes and returns the element as a source
// element.
func (mp *markupParser) writeAttrs(e *parser.Element) (sourceElement, error) {
	el := newSourceElement(e.Name)
	for _, a := range e.Attributes {
		switch a := a.(type) {
		case *parser.ConstantAttribute:
			mp.write(" " + a.Key.String() + `="` + a.Value + `"`)
			if key, ok := strings.CutPrefix(a.Key.String(), "phx-value-"); ok {
				el.values[key] = phxLiteral(a.Value)
			}
		case *parser.ExpressionAttribute:
			if key, ok := strings.CutPrefix(a.Key.String(), "phx-value-"); ok {
				mp.write(" " + a.Key.String() + `="`)
				el.values[key] = phxExpression(a.Expression.Value, mp.openSlot(a.Expression.Value, a.Expression.Range.From))
				mp.write(`"`)
				continue
			}
			ref, err := handlerRefOf(a.Expression.Value)
			if err != nil {
				return el, fmt.Errorf("<%s> %s: %w", e.Name, a.Key.String(), err)
			}
			el.targets = append(el.targets, ref)
			mp.write(" " + a.Key.String() + `="` + ref.method + `"`)
		default:
			return el, fmt.Errorf("<%s>: %T is not supported yet", e.Name, a)
		}
	}
	return el, nil
}

// stateParam is the template's state parameter, the one after lv, a
// pointer to a type in this package acting as a target for browser events. A
// template with handlers and no such parameter has no target to dispatch to.
func (t liveTempl) stateParam() (gosrc.Param, error) {
	if len(t.params) < 2 {
		return gosrc.Param{}, errors.New("handlers need a state parameter after lv")
	}
	state := t.params[1]
	if !state.Type.Pointer || state.Type.Pkg != "" || state.Type.Name == "" {
		return gosrc.Param{}, errors.New("the state parameter must be a pointer to a type of this package")
	}
	return state, nil
}
