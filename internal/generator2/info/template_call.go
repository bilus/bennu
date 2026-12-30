package info

import (
	parser "github.com/a-h/templ/parser/v2"

	"github.com/bilus/bennu/internal/generator2/info/internal/typecheck"
)

// TemplateCall describes a call to a template, example:
//
//	@cellPanel(lv, &b.Left)
type TemplateCall struct {
	node   *parser.TemplElementExpression
	callee Template
	path   *Path // nil for a call that names no part of the caller's state
}

// Node returns the call's node in the templ file.
func (c TemplateCall) Node() *parser.TemplElementExpression {
	return c.node
}

// Callee returns the called template.
func (c TemplateCall) Callee() Template {
	return c.callee
}

// Path returns the way from the caller's state to the part that the call
// passes as the callee's state. It reports false for a call of any other
// form.
//
//	@cellPanel(lv, &b.Left)    the field Left, in a template with lv bennu.Ctx and b *Board
func (c TemplateCall) Path() (Path, bool) {
	if c.path == nil {
		var zero Path
		return zero, false
	}
	return *c.path, true
}

// collectTemplateCalls returns the calls to templates of the caller's own
// package, with the callee that the type check resolves, example:
//
//	@cellPanel(lv, &b.Left)
func collectTemplateCalls(files []TemplFile, decls *typecheck.Declarations, defs *typecheck.Definitions) map[*parser.TemplElementExpression]TemplateCall {
	found := map[*parser.TemplElementExpression]TemplateCall{}
	for _, f := range files {
		for _, n := range f.file.Tree.Nodes {
			node, ok := n.(*parser.HTMLTemplate)
			if !ok {
				continue
			}
			decl, ok := decls.LookupFunctionDecl(node)
			if !ok {
				continue
			}
			caller := zeroTemplate
			if templ, ok := newTemplDecl(decl); ok {
				caller = newTemplate(templ)
			}
			for _, c := range templateCallNodes(node.Children) {
				callee, ok := calledTemplate(defs, c, decl.PkgPath)
				if !ok {
					continue
				}
				checked, _ := defs.LookupExpression(&c.Expression)
				if checked.TemplateCall == nil {
					continue
				}
				found[c] = TemplateCall{node: c, callee: callee, path: statePath(*checked.TemplateCall, caller, callee)}
			}
		}
	}
	return found
}

// calledTemplate returns the template that a call names, as the type check
// resolves it. It reports false for a function that is no template of the
// package pkgPath, and for a template with a receiver.
//
//	@cellPanel(lv, &b.Left)    the template cellPanel, not a parameter of that name
func calledTemplate(defs *typecheck.Definitions, c *parser.TemplElementExpression, pkgPath string) (Template, bool) {
	checked, ok := defs.LookupExpression(&c.Expression)
	if !ok || checked.Func == nil || checked.Func.PkgPath != pkgPath || checked.Func.Receiver != nil {
		return zeroTemplate, false
	}
	templ, ok := newTemplDecl(*checked.Func)
	if !ok {
		return zeroTemplate, false
	}
	return newTemplate(templ), true
}

func templateCallNodes(nodes []parser.Node) []*parser.TemplElementExpression {
	var found []*parser.TemplElementExpression
	for _, n := range nodes {
		switch n := n.(type) {
		case *parser.TemplElementExpression:
			found = append(found, n)
		case *parser.Element:
			found = append(found, templateCallNodes(n.Children)...)
		}
	}
	return found
}

// statePath returns the way from the caller's state to the part that a
// call passes as the callee's state, or nil for a call of any other form:
// the caller's Ctx, then a direct or nested field of the caller's state,
// with optional parentheses, * and &.
//
//	cellPanel(lv, &b.Left)        the field Left
//	cellPanel(lv, b.Right)        the pointer field Right
//	cellPanel(lv, &b.Mid.Deep)    the field Mid, then its field Deep
func statePath(call typecheck.TemplateCall, caller, callee Template) *Path {
	ctx, hasCtx := caller.Ctx()
	state, hasState := caller.State()
	if _, ok := callee.State(); !ok || !hasCtx || !hasState || len(call.Args) < 2 {
		return nil
	}
	if !call.Args[0].IsParam(ctx.name) || !call.Args[1].IsFieldOf(state.name) {
		return nil
	}
	var steps []Step
	for _, name := range call.Args[1].FieldNames() {
		steps = append(steps, NewFieldStep(name))
	}
	path := NewPath(steps...)
	return &path
}
