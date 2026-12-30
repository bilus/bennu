package typecheck

import (
	"go/ast"
	goparser "go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
	"golang.org/x/tools/go/packages"
)

// MethodValue is a method selected on a receiver.
//
//	c.Other.Inc    receiver c.Other, method Inc
type MethodValue struct {
	Receiver Expression
	Expr     parser.Expression // its text and place in the templ file
	method   *types.Func
}

// MethodCall represents a call to a method.
//
//	c.Add(lv, 5)    method value c.Add, arguments lv and 5
type MethodCall struct {
	Method MethodValue
	Args   []Expression
}

// TemplateCall holds the arguments of a call or conversion after @.
//
//	cellPanel(lv, &b.Left)    arguments lv and &b.Left
type TemplateCall struct {
	Args []Expression
}

// Name returns the method's name.
func (m MethodValue) Name() string {
	if m.method == nil {
		return ""
	}
	return m.method.Name()
}

// IsVariadic reports whether the method's last parameter is variadic.
//
//	func (c *Counter) Add(lv bennu.Ctx, ns ...int)    true
func (m MethodValue) IsVariadic() bool {
	return m.method != nil && m.method.Signature().Variadic()
}

// IsParam matches the named parameter, ignoring parentheses, * and &.
//
//	c, (c), (*c)      true for c
//	c.Other, f(c)     false
func (e Expression) IsParam(name string) bool {
	return len(e.fields) == 0 && isParam(e.root, name)
}

// IsFieldOf matches fields of the named parameter, ignoring parentheses, *
// and &.
//
//	c.Other, &c.A.B    true for c
func (e Expression) IsFieldOf(name string) bool {
	return len(e.fields) > 0 && isParam(e.root, name)
}

// FieldNames returns the names of the fields after the root, in source
// order.
//
//	&b.Mid.Deep    Mid, Deep
func (e Expression) FieldNames() []string {
	names := make([]string, 0, len(e.fields))
	for _, f := range e.fields {
		names = append(names, f.Name())
	}
	return names
}

// PointerParam returns a parameter for a pointer to the expression's value.
// It reports false unless the value's type, or the type that it points to,
// is a named type of the checked package that is no interface.
//
//	b.Left of the type Cell, b.Right of the type *Cell    c *Cell
func (e Expression) PointerParam() (Param, bool) {
	if e.Type.Type == nil {
		return Param{Name: "", Type: Type{Type: nil, Fragment: "", Results: nil}, Imports: nil}, false
	}
	t := types.Unalias(e.Type.Type)
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}
	named, ok := t.(*types.Named)
	if !ok || types.IsInterface(named) || named.TypeArgs().Len() > 0 || e.root == nil || named.Obj().Pkg() != e.root.Pkg() {
		return Param{Name: "", Type: Type{Type: nil, Fragment: "", Results: nil}, Imports: nil}, false
	}
	name := named.Obj().Name()
	return Param{
		Name:    strings.ToLower(name[:1]),
		Type:    Type{Type: types.NewPointer(named), Fragment: "*" + name, Results: nil},
		Imports: nil,
	}, true
}

// IsLocal reports whether the expression starts at a local variable of that
// name.
//
//	c, c.Other    true for c when c is local
func (e Expression) IsLocal(name string) bool {
	return e.root != nil && e.root.Kind() == types.LocalVar && e.root.Name() == name
}

// excerpt cuts parts out of one templ expression by the nodes of its copy
// in the check file.
type excerpt struct {
	expr  parser.Expression
	start token.Pos // the place of the expression's first byte in the check file; NoPos for a text that Go cannot parse
}

// newExcerpt returns the excerpt of an expression with its checked node.
// The node starts as far into the text as the text's own first node.
// NOTE: emitExpression writes the expression's text unchanged.
func newExcerpt(e parser.Expression, checked ast.Expr) excerpt {
	written, err := goparser.ParseExpr(e.Value)
	if err != nil {
		return excerpt{expr: e, start: token.NoPos}
	}
	return excerpt{expr: e, start: checked.Pos() - (written.Pos() - 1)}
}

// of returns the text and place of one node of the checked expression. The
// whole expression stands for a node outside it, and for every node of a
// text that Go cannot parse.
//
//	c.Inc of c.Inc(lv)
func (x excerpt) of(n ast.Node) parser.Expression {
	from, to := int(n.Pos()-x.start), int(n.End()-x.start)
	if x.start == token.NoPos || from < 0 || from > to || to > len(x.expr.Value) {
		return x.expr
	}
	start := advance(x.expr.Range.From, x.expr.Value[:from])
	end := advance(start, x.expr.Value[from:to])
	return parser.Expression{Value: x.expr.Value[from:to], Range: parser.Range{From: start, To: end}}
}

// methodOf returns an event expression as a method value or as a method
// call, and nil twice for any other expression, such as a field.
//
//	c.Inc        a method value
//	c.Inc(lv)    a method call
//	c.Count      neither
func methodOf(pkg *packages.Package, e parser.Expression, expr ast.Expr) (*MethodValue, *MethodCall) {
	info := pkg.TypesInfo
	x := ast.Unparen(expr)
	call, isCall := x.(*ast.CallExpr)
	if isCall {
		x = ast.Unparen(call.Fun)
	}
	sel, ok := x.(*ast.SelectorExpr)
	if !ok || info.Selections[sel] == nil || info.Selections[sel].Kind() != types.MethodVal {
		return nil, nil
	}
	method, ok := info.Selections[sel].Obj().(*types.Func)
	if !ok {
		return nil, nil
	}
	at := newExcerpt(e, expr)
	if !isCall {
		value := newMethodValue(pkg, at, sel, method, e)
		return &value, nil
	}
	called := newMethodCall(pkg, at, newMethodValue(pkg, at, sel, method, at.of(call.Fun)), call.Args)
	return nil, &called
}

// newMethodValue returns the method value of a selector with its method.
// The text is the method value's own, at its place in the templ file.
func newMethodValue(pkg *packages.Package, at excerpt, sel *ast.SelectorExpr, method *types.Func, text parser.Expression) MethodValue {
	return MethodValue{Receiver: newExpression(pkg, at, sel.X), Expr: text, method: method}
}

// newMethodCall returns the call of a method value with those arguments.
func newMethodCall(pkg *packages.Package, at excerpt, value MethodValue, args []ast.Expr) MethodCall {
	call := MethodCall{Method: value, Args: make([]Expression, 0, len(args))}
	for _, a := range args {
		call.Args = append(call.Args, newExpression(pkg, at, a))
	}
	return call
}

// newTemplateCall collects the arguments of a call or conversion after @.
func newTemplateCall(pkg *packages.Package, at excerpt, args []ast.Expr) *TemplateCall {
	call := TemplateCall{Args: make([]Expression, 0, len(args))}
	for _, a := range args {
		call.Args = append(call.Args, newExpression(pkg, at, a))
	}
	return &call
}

// newExpression returns the part x of a checked expression.
//
//	c.Other of c.Other.Inc
func newExpression(pkg *packages.Package, at excerpt, x ast.Expr) Expression {
	root, fields := fieldPath(pkg.TypesInfo, x)
	part := Expression{
		Expr:         at.of(x),
		Type:         Type{Type: nil, Fragment: "", Results: nil},
		Imports:      collectImportsInNodes(pkg, x),
		Func:         nil,
		MethodValue:  nil,
		MethodCall:   nil,
		TemplateCall: nil,
		root:         root,
		fields:       fields,
	}
	if t := pkg.TypesInfo.TypeOf(x); t != nil {
		part.Type = typeOf(pkg, t)
	}
	return part
}

// fieldPath ignores parentheses, * and &. It returns the root variable
// and the fields in source order, with nil for a root such as f().
//
//	&c.A.B    c, with the fields A and B
func fieldPath(info *types.Info, x ast.Expr) (*types.Var, []*types.Var) {
	var fields []*types.Var
	root := pointee(x)
	for {
		sel, ok := root.(*ast.SelectorExpr)
		if !ok || info.Selections[sel] == nil || info.Selections[sel].Kind() != types.FieldVal {
			break
		}
		field, ok := info.Selections[sel].Obj().(*types.Var)
		if !ok {
			break
		}
		fields = append(fields, field)
		root = pointee(sel.X)
	}
	slices.Reverse(fields)
	return variableOf(info, root), fields
}

// pointee removes the parentheses, * and & around an expression.
//
//	(*c)    c
func pointee(x ast.Expr) ast.Expr {
	for {
		switch outer := x.(type) {
		case *ast.ParenExpr:
			x = outer.X
		case *ast.StarExpr:
			x = outer.X
		case *ast.UnaryExpr:
			if outer.Op != token.AND {
				return x
			}
			x = outer.X
		default:
			return x
		}
	}
}

// variableOf returns the variable named by an expression, and nil for any
// other expression.
func variableOf(info *types.Info, x ast.Expr) *types.Var {
	id, ok := x.(*ast.Ident)
	if !ok {
		return nil
	}
	v, _ := info.Uses[id].(*types.Var)
	return v
}

// isParam reports whether a variable is a function's parameter of that name.
func isParam(v *types.Var, name string) bool {
	return v != nil && v.Kind() == types.ParamVar && v.Name() == name
}

// advance returns the position after the text that starts at p.
func advance(p parser.Position, text string) parser.Position {
	p.Index += int64(len(text))
	lines := strings.Count(text, "\n")
	// The text is a part of one expression, far below the limits.
	if lines == 0 {
		p.Col += uint32(len(text)) //nolint:gosec // see above
		return p
	}
	p.Line += uint32(lines)                                       //nolint:gosec // see above
	p.Col = uint32(len(text) - strings.LastIndex(text, "\n") - 1) //nolint:gosec // see above
	return p
}
