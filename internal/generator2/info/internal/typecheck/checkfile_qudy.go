//go:build qudy || generate

package typecheck

import (
	"fmt"
	"slices"

	parser "github.com/a-h/templ/parser/v2"
)

//go:generate qudy -runtime -emit emitOutsideCapture -o checkfile_qudy_gen.go checkfile_qudy.go

// emitCheckFile writes the type check file of one templ file. If `definitions`
// is true, it writes the code to type-check the template's definitions,
// otherwise only the declarations are type-checked.
//
//	package main
//
//	import "github.com/a-h/templ"
//
//	/*line page.templ:3:1*/import "github.com/bilus/bennu"
//
//	func /*line page.templ:5:7*/page(lv bennu.Ctx, c *Counter) (_ templ.Component) {
//		{
//		ctx := templ.InitializeContext(nil)
//		_ = ctx
//		func(any, ...error) {}(/*line page.templ:6:8*/c.Count)
//		}
//		return nil
//	}
func emitCheckFile(s TemplFile, definitions bool) {
	//`~{s.Tree.Package.Expression.Value}
	if !importsTempl(s) {
		// templ always inserts the imports into the generated .go, so a templ file may
		// use it without an implicit import.
		//`
		//`import "github.com/a-h/templ"
	}
	for _, n := range s.Tree.Nodes {
		switch n := n.(type) {
		case *parser.TemplateFileGoExpression:
			at := locationOf(s.Path, n.Expression)
		//`
		//`~{at.lineDirective()}~{n.Expression.Value}
		case *parser.CSSTemplate:
			emitCSSDecl(s.Path, n, definitions)
		case *parser.ScriptTemplate:
			at := locationOf(s.Path, n.Name)
			//`
			//`func ~{at.lineDirective()}~{n.Name.Value}(~{n.Parameters.Value}) templ.ComponentScript { return templ.ComponentScript{} }
		case *parser.HTMLTemplate:
			at := locationOf(s.Path, n.Expression)
			// A template's call is a value in templ's own file, as in
			// @card(badge()). The result has a name, so a code block may
			// hold a bare return.
			//`
			//`func ~{at.lineDirective()}~{n.Expression.Value} (_ templ.Component) {
			if definitions {
				// templ's own file declares ctx inside the template's
				// function. The block keeps it apart from a parameter
				// of that name.
				//`	{
				//`	ctx := templ.InitializeContext(nil)
				//`	_ = ctx
				emitBody(s.Path, templateBody(n))
				//`	}
			}
			//`	return nil
			//`}
		}
	}
}

// emitBody writes the statements of a template's body.
//
//	func(any, ...error) {}(/*line page.templ:6:8*/c.Count)
//	if /*line page.templ:7:5*/c.Count > 0 {
//	func(any, ...error) {}(/*line page.templ:8:9*/c.Label)
//	}
func emitBody(path string, nodes []bodyNode) {
	for _, n := range nodes {
		switch n := n.(type) {
		case ifNode:
			emitIf(path, n.branches)
		case forNode:
			emitFor(path, n)
		case expressionNode:
			emitExpression(path, n.expr)
			if len(n.children) > 0 {
				emitChildren(path, n.children)
			}
		}
	}
}

// emitExpression writes the statement of an expression or of a code block.
func emitExpression(path string, e uncheckedExpression) {
	at := locationOf(path, *e.expr)
	switch {
	case e.kind == codeBlock, e.isStatement():
	//`	~{at.lineDirective()}~{e.expr.Value}
	case e.kind == handlerExpression, e.kind == elementExpression:
	//`	_ = ~{at.lineDirective()}~{e.expr.Value}
	case e.kind == classExpression:
	// templ's own file holds the items in this form.
	//`	_ = []any{~{at.lineDirective()}~{e.expr.Value}}
	case e.kind == styleExpression:
	// templ passes the values to a function with these
	// parameters, SanitizeStyleAttributeValues.
	//`	func(...any) {}(~{at.lineDirective()}~{e.expr.Value})
	default:
		// A call's arguments may be the results of a call, so
		// this accepts a single value and a value plus an error:
		// { name } and { greeting(name) }, where greeting
		// returns (string, error). _ = greeting(name) would not
		// compile.
		// NOTE: templ.JoinStringErrs duplicates the logic.
		//`	func(any, ...error) {}(~{at.lineDirective()}~{e.expr.Value})
	}
}

// emitChildren writes a call's children as a function of their own, so a
// code block in them may return and use ctx.
//
//	_ = func() (_ error) {
//	ctx := templ.InitializeContext(nil)
//	_ = ctx
//	func(any, ...error) {}(/*line page.templ:8:9*/c.Label)
//	return nil
//	}
//
// NOTE: templ's generator writes them as a call of templruntime.GeneratedTemplate.
func emitChildren(path string, children []bodyNode) {
	//`	_ = func() (_ error) {
	//`	ctx := templ.InitializeContext(nil)
	//`	_ = ctx
	emitBody(path, children)
	//`	return nil
	//`	}
}

// emitIf writes an if as Go's if statement, so each branch keeps the
// variables of its condition and of its code blocks to itself.
func emitIf(path string, branches []branch) {
	for i, b := range branches {
		if b.condition == nil {
			//`	} else {
			emitBody(path, b.body)
			continue
		}
		at := locationOf(path, *b.condition)
		if i == 0 {
			//`	if ~{at.lineDirective()}~{b.condition.Value} {
		} else {
			//`	} else if ~{at.lineDirective()}~{b.condition.Value} {
		}
		emitBody(path, b.body)
	}
	//`	}
}

// emitFor writes a for as Go's for statement, so its nodes see the
// variables of its clause.
//
//	for /*line page.templ:7:6*/_, n := range c.Names {
//	func(any, ...error) {}(/*line page.templ:8:9*/n)
//	}
func emitFor(path string, n forNode) {
	at := locationOf(path, *n.clause)
	//`	for ~{at.lineDirective()}~{n.clause.Value} {
	emitBody(path, n.body)
	//`	}
}

// emitCSSDecl writes the function of a css declaration.
//
//	func /*line page.templ:3:5*/bar(px int) templ.CSSClass {
//		func(any, ...error) {}(/*line page.templ:4:12*/fmt.Sprintf("%dpx", px))
//		return nil
//	}
func emitCSSDecl(path string, n *parser.CSSTemplate, definitions bool) {
	at := locationOf(path, n.Expression)
	//`
	//`func ~{at.lineDirective()}~{n.Expression.Value} templ.CSSClass {
	if definitions {
		for _, e := range cssExpressions(n) {
			at := locationOf(path, *e.expr)
			//`	func(any, ...error) {}(~{at.lineDirective()}~{e.expr.Value})
		}
	}
	//`	return nil
	//`}
}

// importsTempl reports whether the templ file imports templ's package under
// the name templ.
func importsTempl(s TemplFile) bool {
	return slices.ContainsFunc(s.Imports(), func(i ImportStatement) bool {
		return i.Path == "github.com/a-h/templ" && (i.Name == "" || i.Name == "templ")
	})
}

func emitOutsideCapture(format string, args ...any) {
	panic(fmt.Sprintf("typecheck: output outside qudyCapture: "+format, args...))
}
