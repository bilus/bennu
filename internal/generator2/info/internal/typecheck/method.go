package typecheck

import (
	"go/ast"
	"go/types"
)

// MethodValue is a method selected on a receiver.
//
//	c.Other.Inc    method Inc
type MethodValue struct {
	method *types.Func
}

// MethodCall represents a call to a method.
//
//	c.Add(lv, 5)    method value c.Add
type MethodCall struct {
	Method MethodValue
}

// Name returns the method's name.
func (m MethodValue) Name() string {
	if m.method == nil {
		return ""
	}
	return m.method.Name()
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
		value := newMethodValue(method)
		return &value, nil
	}
	called := newMethodCall(newMethodValue(method))
	return nil, &called
}

// newMethodValue returns the method value of a method.
func newMethodValue(method *types.Func) MethodValue {
	return MethodValue{method: method}
}

// newMethodCall returns the call of a method value.
func newMethodCall(value MethodValue) MethodCall {
	return MethodCall{Method: value}
}
