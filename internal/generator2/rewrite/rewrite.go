// Package rewrite changes templ's trees before the Go files are emitted,
// so templ's generator and the tree functions write the same code for the
// parts that bennu adds to a template.
package rewrite

import (
	"fmt"
	"go/ast"
	goparser "go/parser"
	"slices"
	"strconv"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/bilus/bennu/internal/generator2/info"
	"github.com/bilus/bennu/internal/generator2/internal/generr"
)

// livegenPath is the import path of the runtime's package for generated
// code.
const livegenPath = "github.com/bilus/bennu/livegen"

// Handlers rewrites each handler attribute of the file into the runtime's
// call for the event's name, in place. It changes an attribute's text and
// adds the runtime's import; it replaces no node. It returns the first
// rejected handler's error.
//
//	<button phx-click={ c.Inc }>+</button>
//	<button phx-click={ livegen.On(lv, "Inc", livegen.Method[func(bennu.Ctx)](c.Inc)) }>+</button>
func Handlers(p *info.Package, f info.TemplFile) error {
	for _, a := range p.Attributes(f) {
		if r, ok := a.(info.RejectedHandlerAttribute); ok {
			return generr.WrapTemplateError(f.Path(), r.Err())
		}
	}
	rewritten := false
	for _, a := range p.Attributes(f) {
		h, ok := a.(info.HandlerAttribute)
		if !ok {
			continue
		}
		witnessed := witnessedHandler(h, h.MethodValue(), f.Path())
		for _, p := range h.ValueParams() {
			addReferencedImports(f, p.Imports())
		}
		var emitErr error
		a.Node().Expression.Value = qudyCapture(func() { emitErr = emitHandlerCall(h, witnessed) })
		if emitErr != nil {
			return emitErr
		}
		rewritten = true
	}
	if rewritten {
		addImport(f, livegenPath)
	}
	return nil
}

// Values gives each value expression of the file its place in the templ
// file, in place, so the compiler reports a mistake inside it there. It
// puts a text or an attribute's value whose type has a String method into
// the runtime's call of that method, and adds the runtime's import for it.
// It changes an expression's text and replaces no node.
//
//	<p title={ s.At }>{ s.At }</p>
//	<p title={ livegen.String(s.At) }>{ livegen.String(s.At) }</p>
func Values(p *info.Package, f info.TemplFile) {
	usesRuntime := false
	for _, text := range p.Texts(f) {
		text.Node().Value = marked(*text.Node(), f.Path())
		if text.Type().IsStringer() {
			text.Node().Value = stringCall(text.Node().Value)
			usesRuntime = true
		}
	}
	for _, a := range p.Attributes(f) {
		if _, ok := a.(info.HandlerAttribute); ok {
			continue // Handlers has marked the handler's method.
		}
		a.Node().Expression.Value = marked(a.Node().Expression, f.Path())
		if valued, ok := a.(info.ExpressionAttribute); ok && valued.Expression().Type().IsStringer() {
			a.Node().Expression.Value = stringCall(a.Node().Expression.Value)
			usesRuntime = true
		}
	}
	if usesRuntime {
		addImport(f, livegenPath)
	}
}

// TemplateCalls rewrites each call that passes a field of the caller's
// state, in place: the call's Ctx becomes the Ctx of that field. It changes
// a call's text and replaces no node.
//
//	@cellPanel(lv, &b.Left)
//	@cellPanel(lv.WithField("Left"), &b.Left)
func TemplateCalls(p *info.Package, f info.TemplFile) error {
	for _, n := range f.Tree().Nodes {
		node, ok := n.(*parser.HTMLTemplate)
		if !ok {
			continue
		}
		for _, c := range templateCalls(node.Children) {
			call, ok := p.LookupTemplateCall(c)
			if !ok {
				continue
			}
			path, ok := call.Path()
			if !ok {
				continue
			}
			rewritten, err := withPathCtx(c.Expression.Value, path)
			if err != nil {
				return generr.WrapTemplateError(f.Path(), generr.NewSyntaxError(c.Expression.Range.From, "%w", err))
			}
			c.Expression.Value = rewritten
		}
	}
	return nil
}

// templateCalls returns the calls among the nodes and below their
// elements.
func templateCalls(nodes []parser.Node) []*parser.TemplElementExpression {
	var found []*parser.TemplElementExpression
	for _, n := range nodes {
		switch n := n.(type) {
		case *parser.TemplElementExpression:
			found = append(found, n)
		case *parser.Element:
			found = append(found, templateCalls(n.Children)...)
		}
	}
	return found
}

// withPathCtx returns a call's text with its first argument, the Ctx,
// replaced by the Ctx at the path's end.
//
//	cellPanel(lv, &b.Left)    cellPanel(lv.WithField("Left"), &b.Left)
//	cellPanel(*&lv, &b.Left)  cellPanel((*&lv).WithField("Left"), &b.Left)
func withPathCtx(call string, path info.Path) (string, error) {
	parsed, err := goparser.ParseExpr(call)
	if err != nil {
		return "", fmt.Errorf("internal error: the call %s: %w", call, err)
	}
	expr, ok := parsed.(*ast.CallExpr)
	if !ok || len(expr.Args) == 0 {
		return "", fmt.Errorf("internal error: %s is no call with a Ctx argument", call)
	}
	from, to := int(expr.Args[0].Pos())-1, int(expr.Args[0].End())-1
	// A method call has higher precedence than unary * and &.
	parenthesized := false
	switch expr.Args[0].(type) {
	case *ast.StarExpr, *ast.UnaryExpr:
		parenthesized = true
	}
	var emitErr error
	ctx := qudyCapture(func() { emitErr = emitPathCtx(call[from:to], parenthesized, path) })
	if emitErr != nil {
		return "", emitErr
	}
	return call[:from] + ctx + call[to:], nil
}

// addImport adds the import of path to the templ file, unless the file
// declares it already.
func addImport(f info.TemplFile, path string) {
	if hasImport(f, path) {
		return
	}
	insertImport(f, info.NewImportStatement("", path))
}

// addReferencedImports adds missing imports for handler parameter types. It
// checks both name and path.
//
//	other.Amount    import other "example.com/model"
func addReferencedImports(f info.TemplFile, refs []info.ImportReference) {
	for _, r := range refs {
		if !slices.Contains(f.Imports(), r.Statement()) {
			insertImport(f, r.Statement())
		}
	}
}

// insertImport puts the import before the other nodes of the templ file.
func insertImport(f info.TemplFile, i info.ImportStatement) {
	text := "import " + strconv.Quote(i.Path())
	if i.Name() != "" {
		text = "import " + i.Name() + " " + strconv.Quote(i.Path())
	}
	tree := f.Tree()
	imp := &parser.TemplateFileGoExpression{Expression: newExpression(text), BeforePackage: false}
	tree.Nodes = slices.Insert(tree.Nodes, 0, parser.TemplateFileNode(imp))
}

// hasImport reports whether the templ file imports path, under any name.
func hasImport(f info.TemplFile, path string) bool {
	return slices.ContainsFunc(f.Imports(), func(i info.ImportStatement) bool { return i.Path() == path })
}

// newExpression creates an expression with the text and no place in a file.
func newExpression(text string) parser.Expression {
	var e parser.Expression
	e.Value = text
	return e
}
