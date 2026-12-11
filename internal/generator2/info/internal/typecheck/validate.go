package typecheck

import (
	"errors"
	"fmt"
	goparser "go/parser"
	"go/scanner"
	"go/token"
	"strings"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/bilus/bennu/internal/generator2/internal/generr"
)

// validateTemplFile returns an error for each declaration, attribute name
// and expression of the file that bennu refuses, at its place in the file.
func validateTemplFile(f TemplFile, decls map[*parser.HTMLTemplate]FunctionDecl) error {
	var errs []error
	for _, n := range f.Tree.Nodes {
		switch n := n.(type) {
		case *parser.HTMLTemplate:
			if decl, ok := decls[n]; ok {
				if err := validateTemplDecl(decl); err != nil {
					errs = append(errs, generr.WrapTemplateError(f.Path, generr.NewSyntaxError(n.Expression.Range.From, "%w", err)))
				}
			}
			// The readers of KindOfAttribute after this point drop
			// its error.
			errs = append(errs, validateAttributes(f.Path, n.Children))
			// The check file of the definitions holds each expression
			// as Go code, so one text that is no Go breaks the whole
			// file.
			errs = append(errs, validateExpressions(f.Path, collectExpressions(n)))
			errs = append(errs, validateHeaders(f.Path, templateBody(n))...)
		case *parser.CSSTemplate:
			errs = append(errs, validateExpressions(f.Path, cssExpressions(n)))
		}
	}
	return errors.Join(errs...)
}

// validateTemplDecl returns an error for a first parameter that is a pointer
// to the Ctx, and for a live template with type parameters.
func validateTemplDecl(decl FunctionDecl) error {
	if len(decl.Params) == 0 {
		return nil
	}
	first := decl.Params[0].Type
	if elem, ok := first.Elem(); ok && IsRuntimeCtx(elem.Type) { // Detect a common user error.
		return fmt.Errorf("the first parameter of the template %s is a pointer to the Ctx (%s); use %s", decl.Name, first.Fragment, elem.Fragment)
	}
	if decl.Generic && IsRuntimeCtx(first.Type) {
		// TODO(bilus): Add support for generic state types.
		return fmt.Errorf("generic live templates are not supported: template %s has type parameters", decl.Name)
	}
	return nil
}

// validateAttributes returns an error for each attribute name that bennu
// refuses, among the nodes and the elements below them, in the order of
// the markup.
func validateAttributes(path string, nodes []parser.Node) error {
	var errs []error
	for _, a := range ExpressionAttributes(nodes) {
		if _, err := KindOfAttribute(a.Element, a.Node); err != nil {
			errs = append(errs, generr.WrapTemplateError(path, generr.NewSyntaxError(a.Node.Range.From, "%w", err)))
		}
	}
	return errors.Join(errs...)
}

// validateExpressions returns an error for each expression with malformed
// Go source.
func validateExpressions(path string, exprs []uncheckedExpression) error {
	var errs []error
	for _, e := range exprs {
		errs = append(errs, e.validateSyntax(path))
	}
	return errors.Join(errs...)
}

// validateSyntax returns an error for an expression that is empty, that is no
// Go, or that ends in a // comment, and nil for any other. A list of classes
// or styles may be empty.
//
//	{ }                  an expression in braces is empty
//	{ c. }               expected selector or type assertion, found the closing brace
//	{ c.Count // note    a // comment after a value breaks the expression
//	}
func (e uncheckedExpression) validateSyntax(path string) error {
	if e.kind == codeBlock {
		return e.validateStatements(path)
	}
	at := locationOf(path, *e.expr)
	// The line directive gives each position in the templ file's terms, as
	// the check file does.
	src := at.lineDirective() + e.expr.Value
	last, hasValue := lastToken(src)
	// Go ends a // comment at the line's end, so the code that the check
	// file and templ write after the value becomes part of the comment.
	if hasValue && last.tok == token.COMMENT && strings.HasPrefix(last.lit, "//") {
		return generr.NewGoError(last.pos, "a // comment after a value breaks the expression: move it before the value")
	}
	// A list of classes or styles holds several items, or none, so it is no
	// single expression.
	if e.kind == styleExpression {
		// templ passes a style list to a function, so an item may be a
		// slice with three dots.
		return validateClassOrStyleValue(at, "f("+src+")", "')'")
	}
	if e.isList() {
		return validateClassOrStyleValue(at, "[]any{"+src+"}", "'}'")
	}
	if !hasValue {
		return generr.NewGoError(token.Position{Filename: at.path, Offset: 0, Line: at.line, Column: at.col}, "an expression in braces is empty")
	}
	_, err := goparser.ParseExprFrom(token.NewFileSet(), "", src, goparser.SkipObjectResolution)
	if err == nil {
		return nil
	}
	var list scanner.ErrorList
	if !errors.As(err, &list) || len(list) == 0 {
		return fmt.Errorf("%s: %w", at, err)
	}
	// Go's parser reaches the end of the text where templ's closing brace
	// stands.
	first := list[0]
	return generr.NewGoError(first.Pos, "%s", strings.ReplaceAll(first.Msg, "'EOF'", "the closing brace"))
}

// validateClassOrStyleValue returns an error for the value of a class or
// style attribute, a list of Go expressions, with malformed Go source. The
// text holds the list as the check file does, and closing is Go's name for
// the token after the list.
//
//	class={ "card", 09 }           invalid digit '9' in octal literal
//	style={ "color:red", 09 }      invalid digit '9' in octal literal
func validateClassOrStyleValue(at location, src, closing string) error {
	// The caller has refused a // comment at the list's end, so the closing
	// token stays in place.
	_, err := goparser.ParseExprFrom(token.NewFileSet(), "", src, goparser.SkipObjectResolution)
	if err == nil {
		return nil
	}
	var list scanner.ErrorList
	if !errors.As(err, &list) || len(list) == 0 {
		return fmt.Errorf("%s: %w", at, err)
	}
	// Go's parser reaches the closing token where templ's closing brace
	// stands.
	first := list[0]
	return generr.NewGoError(first.Pos, "%s", strings.ReplaceAll(first.Msg, closing, "the closing brace"))
}

// validateStatements returns an error for a code block with malformed Go
// source, example:
//
//	{{ x := }}    expected operand, found the end of the code block
func (e uncheckedExpression) validateStatements(path string) error {
	at := locationOf(path, *e.expr)
	// A function's body holds the text, as in the check file. Its closing
	// brace stands on a line of its own, so a // comment at the text's end
	// leaves it in place.
	src := "package p\nfunc _() {" + at.lineDirective() + e.expr.Value + "\n}"
	// templ's parser accepts a block with balanced braces alone, so a text
	// that parses stays inside the body.
	_, err := goparser.ParseFile(token.NewFileSet(), "", src, goparser.SkipObjectResolution)
	if err == nil {
		return nil
	}
	var list scanner.ErrorList
	if !errors.As(err, &list) || len(list) == 0 {
		return fmt.Errorf("%s: %w", at, err)
	}
	first := list[0]
	if first.Pos.Offset != len(src)-1 {
		return generr.NewGoError(first.Pos, "%s", first.Msg)
	}
	// Go's parser reaches the body's closing brace where templ's closing
	// braces stand.
	end := token.Position{Filename: at.path, Offset: 0, Line: int(e.expr.Range.To.Line) + 1, Column: int(e.expr.Range.To.Col) + 1}
	return generr.NewGoError(end, "%s", strings.ReplaceAll(first.Msg, "'}'", "the end of the code block"))
}

// validateHeaders returns an error for each condition of an if, each
// clause of a for and each switch with malformed Go source, among the nodes
// and the nodes below them.
func validateHeaders(path string, nodes []bodyNode) []error {
	var errs []error
	for _, n := range nodes {
		switch n := n.(type) {
		case expressionNode:
			errs = append(errs, validateHeaders(path, n.children)...)
		case ifNode:
			for _, b := range n.branches {
				if b.condition != nil {
					errs = append(errs, validateHeader(path, "if", b.condition))
				}
				errs = append(errs, validateHeaders(path, b.body)...)
			}
		case forNode:
			errs = append(errs, validateHeader(path, "for", n.clause))
			errs = append(errs, validateHeaders(path, n.body)...)
		case switchNode:
			errs = append(errs, validateSwitch(path, n))
			for _, c := range n.cases {
				errs = append(errs, validateHeaders(path, c.body)...)
			}
		}
	}
	return errs
}

// validateHeader returns an error for the text between a keyword and its
// opening brace with malformed Go source. templ's parser accepts some of
// them, example:
//
//	if n == 09 {    invalid digit '9' in octal literal
func validateHeader(path, keyword string, header *parser.Expression) error {
	at := locationOf(path, *header)
	// A function's body holds the statement, as in the check file.
	src := "package p\nfunc _() {\n" + keyword + " " + at.lineDirective() + header.Value + " {\n}\n}"
	_, err := goparser.ParseFile(token.NewFileSet(), "", src, goparser.SkipObjectResolution)
	if err == nil {
		return nil
	}
	var list scanner.ErrorList
	if !errors.As(err, &list) || len(list) == 0 {
		return fmt.Errorf("%s: %w", at, err)
	}
	return generr.NewGoError(list[0].Pos, "%s", list[0].Msg)
}

// validateSwitch returns an error for a switch whose tag or case lines hold
// malformed Go source. templ's parser accepts some of them, example:
//
//	case 09:    invalid digit '9' in octal literal
func validateSwitch(path string, n switchNode) error {
	at := locationOf(path, *n.tag)
	// The cases stand in their switch, since the tag decides whether a
	// case holds values or types.
	src := "package p\nfunc _() {\nswitch " + at.lineDirective() + n.tag.Value + " {\n"
	for _, c := range n.cases {
		src += locationOf(path, *c.line).lineDirective() + c.line.Value + "\n"
	}
	src += "}\n}"
	_, err := goparser.ParseFile(token.NewFileSet(), "", src, goparser.SkipObjectResolution)
	if err == nil {
		return nil
	}
	var list scanner.ErrorList
	if !errors.As(err, &list) || len(list) == 0 {
		return fmt.Errorf("%s: %w", at, err)
	}
	return generr.NewGoError(list[0].Pos, "%s", list[0].Msg)
}

// scannedToken is a token of an expression's text, at its place in the
// templ file.
type scannedToken struct {
	pos token.Position
	tok token.Token
	lit string
}

// lastToken returns the last token of a text that starts with a line
// directive, and false for a text without a token other than comments.
func lastToken(src string) (scannedToken, bool) {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, []byte(src), nil, scanner.ScanComments)
	var last scannedToken
	hasValue := false
	for {
		pos, tok, lit := s.Scan()
		switch {
		case tok == token.EOF:
			return last, hasValue
		case pos == file.Pos(0):
			// The line directive itself.
			continue
		case tok == token.SEMICOLON && lit == "\n":
			// Go adds a semicolon at the end of a line.
			continue
		}
		last = scannedToken{pos: fset.Position(pos), tok: tok, lit: lit}
		hasValue = hasValue || tok != token.COMMENT
	}
}
