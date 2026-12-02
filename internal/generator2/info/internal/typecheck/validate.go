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

// validateTemplDecls returns an error for each template with a declaration
// that bennu refuses, at the declaration's place in its templ file.
func validateTemplDecls(files []TemplFile, decls map[*parser.HTMLTemplate]FunctionDecl) error {
	var errs []error
	for _, f := range files {
		for _, n := range f.Tree.Nodes {
			t, ok := n.(*parser.HTMLTemplate)
			if !ok {
				continue
			}
			decl, ok := decls[t]
			if !ok {
				continue
			}
			if err := validateTemplDecl(decl); err != nil {
				errs = append(errs, generr.WrapTemplateError(f.Path, generr.NewSyntaxError(t.Expression.Range.From, "%w", err)))
			}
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

// validateAttributes returns an error for each attribute with a name that
// bennu refuses, at the attribute's place in its templ file.
func validateAttributes(files []TemplFile) error {
	var errs []error
	for _, f := range files {
		for _, n := range f.Tree.Nodes {
			if t, ok := n.(*parser.HTMLTemplate); ok {
				errs = append(errs, refusedAttributes(f.Path, t.Children)...)
			}
		}
	}
	return errors.Join(errs...)
}

// validateSyntax validates the syntax of expressions of each .templ source
// file.
func validateSyntax(files []TemplFile) error {
	var errs []error
	for _, s := range files {
		for _, n := range s.Tree.Nodes {
			var exprs []uncheckedExpression
			switch n := n.(type) {
			case *parser.HTMLTemplate:
				exprs = collectExpressions(n)
			case *parser.CSSTemplate:
				exprs = cssExpressions(n)
			}
			for _, e := range exprs {
				if err := e.validateSyntax(s.Path); err != nil {
					errs = append(errs, err)
				}
			}
		}
	}
	return errors.Join(errs...)
}

// validateSyntax returns an error for an expression that is empty, that is no
// Go, or that ends in a // comment, and nil for any other. A list of classes
// or styles gets the last check alone.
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
	if e.isList() {
		return nil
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

// refusedAttributes returns an error for each refused attribute name of the
// nodes and of the elements below them, in the order of the markup.
func refusedAttributes(path string, nodes []parser.Node) []error {
	var errs []error
	for _, n := range nodes {
		el, ok := n.(*parser.Element)
		if !ok {
			continue
		}
		for _, a := range el.Attributes {
			ea, ok := a.(*parser.ExpressionAttribute)
			if !ok {
				continue
			}
			if _, err := KindOfAttribute(el, ea); err != nil {
				errs = append(errs, generr.WrapTemplateError(path, generr.NewSyntaxError(ea.Range.From, "%w", err)))
			}
		}
		errs = append(errs, refusedAttributes(path, el.Children)...)
	}
	return errs
}
