package typecheck

import (
	"go/ast"
	"go/types"
	"slices"
)

// MethodValue is a method selected on a receiver.
//
//	c.Other.Inc    receiver c.Other, method Inc
type MethodValue struct {
	Receiver Receiver
	method   *types.Func
}

// MethodCall represents a call to a method.
//
//	c.Add(lv, 5)    method value c.Add, arguments lv and 5
type MethodCall struct {
	Method MethodValue
	Args   []Argument
}

// Receiver is a method value's receiver: any expression.
//
//	c, (c), c.Other, f()
type Receiver struct {
	root   *types.Var   // the variable at its root; nil for another root, such as f()
	fields []*types.Var // the fields selected after the root
}

// Argument is one argument of a call: any expression.
//
//	lv, a + 5
type Argument struct {
	variable *types.Var // the variable named by the expression alone; nil for any other
}

// Name returns the method's name.
func (m MethodValue) Name() string {
	if m.method == nil {
		return ""
	}
	return m.method.Name()
}

// IsParam reports whether the receiver is the parameter of that name.
//
//	c, (c)    true for c
func (r Receiver) IsParam(name string) bool {
	return len(r.fields) == 0 && isParam(r.root, name)
}

// IsFieldOf reports whether the receiver is a field below that parameter.
//
//	c.Other, c.A.B    true for c
func (r Receiver) IsFieldOf(name string) bool {
	return len(r.fields) > 0 && isParam(r.root, name)
}

// IsParam reports whether the argument is the parameter of that name.
//
//	lv    true for lv
//	lv.WithID("x")    false
func (a Argument) IsParam(name string) bool {
	return isParam(a.variable, name)
}

// methodOf returns an event expression as a method value or as a method
// call, and nil twice for any other expression, such as a field.
//
//	c.Inc        a method value
//	c.Inc(lv)    a method call
//	c.Count      neither
func methodOf(info *types.Info, expr ast.Expr) (*MethodValue, *MethodCall) {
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
	if !isCall {
		value := newMethodValue(info, sel, method)
		return &value, nil
	}
	called := newMethodCall(info, newMethodValue(info, sel, method), call.Args)
	return nil, &called
}

// newMethodValue returns the method value of a selector with its method.
func newMethodValue(info *types.Info, sel *ast.SelectorExpr, method *types.Func) MethodValue {
	return MethodValue{Receiver: newReceiver(info, sel.X), method: method}
}

// newMethodCall returns the call of a method value with those arguments.
func newMethodCall(info *types.Info, value MethodValue, args []ast.Expr) MethodCall {
	call := MethodCall{Method: value, Args: make([]Argument, 0, len(args))}
	for _, a := range args {
		call.Args = append(call.Args, newArgument(info, a))
	}
	return call
}

// newReceiver returns the receiver written as x.
//
//	c.A.B    the root c, with the fields A and B
func newReceiver(info *types.Info, x ast.Expr) Receiver {
	var fields []*types.Var
	root := ast.Unparen(x)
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
		root = ast.Unparen(sel.X)
	}
	slices.Reverse(fields)
	return Receiver{root: variableOf(info, root), fields: fields}
}

// newArgument returns the argument written as x.
func newArgument(info *types.Info, x ast.Expr) Argument {
	return Argument{variable: variableOf(info, ast.Unparen(x))}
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
