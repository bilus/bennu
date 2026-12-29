package typecheck

import (
	"errors"
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"go/types"
	"maps"
	"slices"

	parser "github.com/a-h/templ/parser/v2"
	"golang.org/x/tools/go/packages"
)

// Expression is an expression in a template's body, or a part of one.
//
//	c.Other.Inc(lv)    with the parts c.Other and lv
type Expression struct {
	// Expr is its text and place in the templ file.
	Expr parser.Expression
	// Type is zero for a class or style attribute, which holds a list.
	Type Type
	// Imports are the imports that the expression uses, sorted by path, name.
	Imports []ImportReference
	// Func is the declaration of the function or method that the
	// expression names, nil for any other expression and for a part.
	Func *FunctionDecl
	// MethodValue is set for an event attribute that is a method value.
	MethodValue *MethodValue
	// MethodCall is set for an event attribute that is a method call.
	MethodCall *MethodCall
	// TemplateCall describes a call or conversion after @. It is nil for
	// any other expression and for a part.
	TemplateCall *TemplateCall

	root   *types.Var   // the variable at its root; nil for another root, such as f()
	fields []*types.Var // the fields selected after the root
}

// Definitions holds the checked bodies of templates.
type Definitions struct {
	expressions map[*parser.Expression]Expression
}

// ParseDefinitions type checks the expressions in each template's body.
func (d *Declarations) ParseDefinitions() (*Definitions, error) {
	defs := &Definitions{expressions: map[*parser.Expression]Expression{}}
	declared := collectDeclared(d.pkgs)
	var errs []error
	for _, pkg := range d.pkgs {
		checked, nodes, err := d.checkDefinitions(pkg)
		if err != nil {
			return nil, err
		}
		if checked == nil {
			continue
		}
		declared[checked.Types] = checked
		defs.addExpressions(checked, declared, d.templates, nodes)
		errs = append(errs, compileErrors(checked, d.files)...)
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	for at, t := range d.templates {
		for _, e := range collectExpressions(t) {
			if e.kind == codeBlock {
				continue
			}
			if _, ok := defs.expressions[e.expr]; !ok {
				return nil, fmt.Errorf("%s:%d: internal error: the type check gives no type for the expression %s", at.path, e.expr.Range.From.Line+1, e.expr.Value)
			}
		}
	}
	return defs, nil
}

// LookupExpression returns information about the expression.
func (d *Definitions) LookupExpression(e *parser.Expression) (Expression, bool) {
	checked, ok := d.expressions[e]
	return checked, ok
}

// checkDefinitions type checks a package again, in memory, with the bodies
// of its templates, and returns the node of each expression in the check
// files. The packages that it imports stay as loaded. It returns nil for a
// package without a templ file.
func (d *Declarations) checkDefinitions(pkg *packages.Package) (*packages.Package, map[uncheckedExpression]ast.Expr, error) {
	nodes := map[uncheckedExpression]ast.Expr{}
	if len(pkg.Syntax) != len(pkg.CompiledGoFiles) {
		return nil, nil, fmt.Errorf("internal error: the package %s has %d files and %d syntax trees", pkg.PkgPath, len(pkg.CompiledGoFiles), len(pkg.Syntax))
	}
	files := slices.Clone(pkg.Syntax)
	live := liveTemplates(d.decls)
	hasTemplates := false
	for i, path := range pkg.CompiledGoFiles {
		s, ok := d.findFile(path)
		if !ok {
			continue
		}
		hasTemplates = true
		// ParseDeclarations has reported each expression that is no Go.
		file, err := goparser.ParseFile(pkg.Fset, path, buildCheckFileSource(s, true /* include definitions */, live),
			goparser.SkipObjectResolution|goparser.ParseComments)
		if err != nil {
			return nil, nil, fmt.Errorf("internal error: the type check file of %s: %w", s.Path, err)
		}
		files[i] = file
		maps.Copy(nodes, expressionNodes(file, s))
	}
	if !hasTemplates {
		return nil, nil, nil
	}
	checkedPackage := &packages.Package{
		PkgPath: pkg.PkgPath,
		Fset:    pkg.Fset,
		Syntax:  files,
		TypesInfo: &types.Info{
			Types:      map[ast.Expr]types.TypeAndValue{},
			Defs:       map[*ast.Ident]types.Object{},
			Uses:       map[*ast.Ident]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
		},
	}
	conf := types.Config{
		Importer: loadedImporter(pkg.Imports),
		Sizes:    pkg.TypesSizes,
		Error: func(err error) {
			if e, ok := err.(types.Error); ok {
				checkedPackage.TypeErrors = append(checkedPackage.TypeErrors, e)
			}
		},
	}
	if pkg.Module != nil && pkg.Module.GoVersion != "" {
		conf.GoVersion = "go" + pkg.Module.GoVersion
	}
	// The errors arrive through conf.Error, and a package with errors
	// still has the types of its correct parts.
	checkedPackage.Types, _ = conf.Check(pkg.PkgPath, pkg.Fset, files, checkedPackage.TypesInfo)
	return checkedPackage, nodes, nil
}

// liveTemplates returns the templates whose first parameter is the
// runtime's Ctx.
func liveTemplates(decls map[*parser.HTMLTemplate]FunctionDecl) map[*parser.HTMLTemplate]bool {
	live := map[*parser.HTMLTemplate]bool{}
	for t, decl := range decls {
		if len(decl.Params) > 0 && IsRuntimeCtx(decl.Params[0].Type.Type) {
			live[t] = true
		}
	}
	return live
}

// loadedImporter resolves an import path to the loaded package's types.
type loadedImporter map[string]*packages.Package

func (l loadedImporter) Import(path string) (*types.Package, error) {
	if path == "unsafe" {
		return types.Unsafe, nil
	}
	pkg, ok := l[path]
	if !ok || pkg.Types == nil {
		return nil, fmt.Errorf("the package %s is not loaded", path)
	}
	return pkg.Types, nil
}

// collectExpressions returns the expressions and the code blocks in a
// template, in the order they appear. It leaves out the conditions of an if,
// which have no type.
//
//	{{ n := c.Count }}<p>{ n }</p>    n := c.Count, n
func collectExpressions(t *parser.HTMLTemplate) []uncheckedExpression {
	return expressionsOf(templateBody(t))
}

// expressionsOf returns the expressions of the nodes, of the branches, fors
// and cases below them and of their calls' children, in the order of the
// markup.
func expressionsOf(nodes []bodyNode) []uncheckedExpression {
	var exprs []uncheckedExpression
	for _, n := range nodes {
		switch n := n.(type) {
		case expressionNode:
			exprs = append(exprs, n.expr)
			exprs = append(exprs, expressionsOf(n.children)...)
		case ifNode:
			for _, b := range n.branches {
				exprs = append(exprs, expressionsOf(b.body)...)
			}
		case forNode:
			exprs = append(exprs, expressionsOf(n.body)...)
		case switchNode:
			for _, c := range n.cases {
				exprs = append(exprs, expressionsOf(c.body)...)
			}
		}
	}
	return exprs
}

// bodyNode is one part of a template's body in the check file.
type bodyNode interface {
	isBodyNode()
}

// expressionNode is an expression or a code block.
type expressionNode struct {
	expr     uncheckedExpression
	children []bodyNode // of a call: the nodes between its braces
}

// ifNode is an if with its branches: the if, each else if, the else.
type ifNode struct {
	branches []branch
}

// forNode is a for with its clause and the nodes between its braces.
//
//	for _, n := range names { ... }    the clause is _, n := range names
type forNode struct {
	clause *parser.Expression
	body   []bodyNode
}

// switchNode is a switch with its tag and its cases.
//
//	switch n := len(name); n { ... }    the tag is n := len(name); n
type switchNode struct {
	tag   *parser.Expression
	cases []switchCase
}

// fallthroughNode is templ's fallthrough at the end of a case.
type fallthroughNode struct {
	from parser.Position
}

func (expressionNode) isBodyNode()  {}
func (ifNode) isBodyNode()          {}
func (forNode) isBodyNode()         {}
func (switchNode) isBodyNode()      {}
func (fallthroughNode) isBodyNode() {}

// branch is one branch of an if with the nodes below it.
type branch struct {
	condition *parser.Expression // nil for an else alone
	body      []bodyNode
}

// switchCase is one case of a switch with its line and the nodes below it.
//
//	case "a", "b":    the line is the whole text, as is default:
type switchCase struct {
	line *parser.Expression
	body []bodyNode
}

// templateBody returns the template's expressions, code blocks, ifs, fors
// and switches as the check file writes them. It returns nil for a template
// with a node that bodyOf does not support, such as a script element.
func templateBody(t *parser.HTMLTemplate) []bodyNode {
	body, ok := bodyOf(t.Children)
	if !ok {
		return nil
	}
	return body
}

// bodyOf returns the body nodes of the nodes, and false for a node that
// it does not support. A node without a Go expression gives no body node.
func bodyOf(nodes []parser.Node) ([]bodyNode, bool) {
	var body []bodyNode
	for _, n := range nodes {
		switch n := n.(type) {
		case *parser.Text, *parser.Whitespace, *parser.DocType, *parser.HTMLComment, *parser.GoComment, *parser.ChildrenExpression:
		case *parser.TemplElementExpression:
			// Children with a node that bodyOf does not support stay out,
			// and the call keeps its types.
			children, _ := bodyOf(n.Children)
			body = append(body, expressionNode{expr: uncheckedExpression{expr: &n.Expression, kind: elementExpression}, children: children})
		case *parser.StringExpression:
			body = append(body, expressionNode{expr: uncheckedExpression{expr: &n.Expression, kind: valueExpression}, children: nil})
		case *parser.GoCode:
			body = append(body, expressionNode{expr: uncheckedExpression{expr: &n.Expression, kind: codeBlock}, children: nil})
		case *parser.Element:
			body = append(body, attributesBody(n, n.Attributes)...)
			below, ok := bodyOf(n.Children)
			if !ok {
				return nil, false
			}
			body = append(body, below...)
		case *parser.IfExpression:
			branches, ok := branchesOf(n)
			if !ok {
				return nil, false
			}
			body = append(body, ifNode{branches: branches})
		case *parser.ForExpression:
			below, ok := bodyOf(n.Children)
			if !ok {
				return nil, false
			}
			body = append(body, forNode{clause: &n.Expression, body: below})
		case *parser.Fallthrough:
			body = append(body, fallthroughNode{from: n.Range.From})
		case *parser.SwitchExpression:
			cases := make([]switchCase, len(n.Cases))
			for i := range n.Cases {
				below, ok := bodyOf(n.Cases[i].Children)
				if !ok {
					return nil, false
				}
				cases[i] = switchCase{line: &n.Cases[i].Expression, body: below}
			}
			body = append(body, switchNode{tag: &n.Expression, cases: cases})
		default:
			return nil, false
		}
	}
	return body, true
}

// branchesOf returns the branches of an if in the order of the markup, and
// false for a node below them that the check file does not hold.
//
//	if a { ... } else if b { ... } else { ... }    a, b, and a branch without a condition
func branchesOf(n *parser.IfExpression) ([]branch, bool) {
	then, ok := bodyOf(n.Then)
	if !ok {
		return nil, false
	}
	branches := []branch{{condition: &n.Expression, body: then}}
	for i := range n.ElseIfs {
		then, ok := bodyOf(n.ElseIfs[i].Then)
		if !ok {
			return nil, false
		}
		branches = append(branches, branch{condition: &n.ElseIfs[i].Expression, body: then})
	}
	if len(n.Else) > 0 {
		otherwise, ok := bodyOf(n.Else)
		if !ok {
			return nil, false
		}
		branches = append(branches, branch{condition: nil, body: otherwise})
	}
	return branches, true
}

// attributesBody returns the body nodes of an element's attributes, in the
// order of the markup. A conditional attribute becomes an if.
//
//	<p title={ a } if ok { lang={ b } }>    a, then an if on ok with b
func attributesBody(el *parser.Element, attrs []parser.Attribute) []bodyNode {
	var body []bodyNode
	for _, a := range attrs {
		switch a := a.(type) {
		case *parser.ExpressionAttribute:
			body = append(body, expressionNode{expr: attributeExpression(el, a), children: nil})
		case *parser.ConditionalAttribute:
			branches := []branch{{condition: &a.Expression, body: attributesBody(el, a.Then)}}
			if len(a.Else) > 0 {
				branches = append(branches, branch{condition: nil, body: attributesBody(el, a.Else)})
			}
			body = append(body, ifNode{branches: branches})
		}
	}
	return body
}

// attributeExpression returns the expression of an element's attribute
// with the kind that decides its statement in the check file.
//
//	<button phx-click={ c.Inc }>+</button>    c.Inc, a handler
func attributeExpression(el *parser.Element, ea *parser.ExpressionAttribute) uncheckedExpression {
	// A URL and a script hold one value each, as any other value does.
	kind := valueExpression
	// A name that bennu refuses holds a value here; the caller
	// reports it.
	switch written, _ := KindOfAttribute(el, ea); written {
	case EventAttribute:
		kind = handlerExpression
	case ClassAttribute:
		kind = classExpression
	case StyleAttribute:
		kind = styleExpression
	case ValueAttribute, URLAttribute, ScriptAttribute:
	}
	return uncheckedExpression{expr: &ea.Expression, kind: kind}
}

// cssExpressions returns the expressions of a css declaration's properties,
// which the check file holds as values.
//
//	css bar(px int) { width: { fmt.Sprintf("%dpx", px) }; }    fmt.Sprintf("%dpx", px)
func cssExpressions(n *parser.CSSTemplate) []uncheckedExpression {
	var exprs []uncheckedExpression
	for _, p := range n.Properties {
		if e, ok := p.(*parser.ExpressionCSSProperty); ok && e.Value != nil {
			exprs = append(exprs, uncheckedExpression{expr: &e.Value.Expression, kind: valueExpression})
		}
	}
	return exprs
}

// uncheckedExpression is an expression or a code block in a template's
// source, before the type check.
type uncheckedExpression struct {
	expr *parser.Expression
	kind expressionKind
}

// expressionKind decides the statement that holds an expression in the
// check file.
type expressionKind int

const (
	// valueExpression is one value, alone or with an error.
	valueExpression expressionKind = iota
	// handlerExpression is the expression of a phx- attribute.
	handlerExpression
	// classExpression is a class attribute's list of items.
	classExpression
	// styleExpression is a style attribute's list of values.
	styleExpression
	// elementExpression is the expression of a template element, a call such as
	// @cellPanel(lv, &b.Left) or a component value such as @comp.
	elementExpression
	// codeBlock is the statements of a code block, {{ x := "A" }}. It has
	// no type.
	codeBlock
)

// isList reports whether the expression is a list, which has no type of
// its own.
func (e uncheckedExpression) isList() bool {
	return e.kind == classExpression || e.kind == styleExpression
}

// isStatement reports whether the body holds the expression as a statement
// of its own. A handler may be a call without a value, which Go accepts as
// a statement alone. templ renders the value of an expression after @, and
// it may be a conversion, which Go refuses as a statement.
//
//	c.Inc(lv)                       c.Inc(lv)
//	c.Inc                           _ = c.Inc
//	templ.ComponentFunc(render)     _ = templ.ComponentFunc(render)
func (e uncheckedExpression) isStatement() bool {
	if e.kind != handlerExpression {
		return false
	}
	parsed, err := goparser.ParseExpr(e.expr.Value)
	if err != nil {
		return false
	}
	_, call := parsed.(*ast.CallExpr)
	return call
}

// addExpressions records the checked expressions.
func (d *Definitions) addExpressions(pkg *packages.Package, declared declaringPackages, templates map[location]*parser.HTMLTemplate, nodes map[uncheckedExpression]ast.Expr) {
	for e, expr := range nodes {
		checked, ok := pkg.TypesInfo.Types[expr]
		if !ok || checked.Type == nil {
			continue
		}
		var typ Type
		if !e.isList() {
			typ = typeOf(pkg, checked.Type)
		}
		named := expr
		// A template call and a handler's call name the function they call.
		if call, ok := expr.(*ast.CallExpr); ok && (e.kind == elementExpression || e.kind == handlerExpression) {
			named = call.Fun
		}
		var value *MethodValue
		var call *MethodCall
		if e.kind == handlerExpression {
			value, call = methodOf(pkg, *e.expr, expr)
		}
		var templateCall *TemplateCall
		if c, ok := expr.(*ast.CallExpr); ok && e.kind == elementExpression {
			templateCall = newTemplateCall(pkg, newExcerpt(*e.expr, expr), c.Args)
		}
		root, fields := fieldPath(pkg.TypesInfo, expr)
		d.expressions[e.expr] = Expression{
			Expr:         *e.expr,
			Type:         typ,
			Imports:      collectImportsInNodes(pkg, expr),
			Func:         declared.lookupNamed(pkg, named, templates),
			MethodValue:  value,
			MethodCall:   call,
			TemplateCall: templateCall,
			root:         root,
			fields:       fields,
		}
	}
}

// expressionNodes returns the node of each expression of the templ file in
// its parsed check file. The check file writes each expression right after
// its own line directive.
//
//	func(any, ...error) {}(/*line page.templ:6:8*/c.Count)    c.Count
func expressionNodes(file *ast.File, s TemplFile) map[uncheckedExpression]ast.Expr {
	written := expressionStarts(file, s)
	starts := slices.Sorted(maps.Keys(written))
	nodes := map[uncheckedExpression]ast.Expr{}
	ast.Inspect(file, func(n ast.Node) bool {
		node, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		after, _ := slices.BinarySearch(starts, node.Pos()+1)
		// A list may hold no item, so its node is the one around its
		// directive: the literal or the call that holds the items.
		for _, start := range starts[after:] {
			if start > node.End() {
				break
			}
			if e := written[start]; e.isList() {
				nodes[e] = node
			}
		}
		if after == 0 {
			return true
		}
		// A comment may stand between the directive and the value, so the
		// node is the first one that starts at the directive's end or later.
		e := written[starts[after-1]]
		if _, found := nodes[e]; !found && !e.isList() {
			nodes[e] = node
		}
		return true
	})
	return nodes
}

// expressionStarts returns each expression of the templ file by the place
// in the check file where its line directive ends.
func expressionStarts(file *ast.File, s TemplFile) map[token.Pos]uncheckedExpression {
	byDirective := map[string]uncheckedExpression{}
	for _, n := range s.Tree.Nodes {
		t, ok := n.(*parser.HTMLTemplate)
		if !ok {
			continue
		}
		for _, e := range collectExpressions(t) {
			if e.kind != codeBlock {
				byDirective[locationOf(s.Path, *e.expr).lineDirective()] = e
			}
		}
	}
	starts := map[token.Pos]uncheckedExpression{}
	for _, group := range file.Comments {
		for _, c := range group.List {
			if e, ok := byDirective[c.Text]; ok {
				starts[c.End()] = e
				// A code block's own text may repeat the comment.
				delete(byDirective, c.Text)
			}
		}
	}
	return starts
}

// typeOf returns the type with its text in the package's own code, and
// with the parts of a call's results.
func typeOf(pkg *packages.Package, t types.Type) Type {
	typ := Type{Type: t, Fragment: types.TypeString(t, types.RelativeTo(pkg.Types)), Results: nil}
	if results, ok := t.(*types.Tuple); ok {
		for v := range results.Variables() {
			typ.Results = append(typ.Results, typeOf(pkg, v.Type()))
		}
	}
	return typ
}

// declaringPackages finds a function's declaration by the package that
// declares it.
type declaringPackages map[*types.Package]*packages.Package

// collectDeclared returns the packages and every package that they import,
// each by its checked package.
func collectDeclared(pkgs []*packages.Package) declaringPackages {
	found := declaringPackages{}
	packages.Visit(pkgs, nil, func(pkg *packages.Package) {
		if pkg.Types != nil {
			found[pkg.Types] = pkg
		}
	})
	return found
}

// lookupNamed returns the declaration of the function or method that an
// expression of pkg names. It returns nil for any other expression, and
// for a method of an interface, which has no declaration with a body.
//
//	c.Inc    func (c *Counter) Inc(lv bennu.Ctx)
func (d declaringPackages) lookupNamed(pkg *packages.Package, e ast.Expr, templates map[location]*parser.HTMLTemplate) *FunctionDecl {
	var name *ast.Ident
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		name = e
	case *ast.SelectorExpr:
		name = e.Sel
	default:
		return nil
	}
	obj, ok := pkg.TypesInfo.Uses[name].(*types.Func)
	if !ok || obj.Pkg() == nil {
		return nil
	}
	// A method of a generic type is declared once, for every instance.
	obj = obj.Origin()
	declaring, ok := d[obj.Pkg()]
	if !ok || declaring.TypesInfo == nil {
		return nil
	}
	for _, file := range declaring.Syntax {
		if obj.Pos() < file.FileStart || obj.Pos() > file.FileEnd {
			continue
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Pos() == obj.Pos() {
				_, isTempl := templates[funcLocation(declaring, fn)]
				found := newFunctionDecl(declaring, fn, obj.Signature(), isTempl)
				return &found
			}
		}
	}
	return nil
}
