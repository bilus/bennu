// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package generator

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/bilus/live-templ/gosrc"
)

// stateType is a template's state type as livegen reads it: the type the
// package declares, with livegen's checks on the handlers a template
// names on it.
type stateType struct{ gosrc.Type }

// bindable reports whether a parameter of this type can be read out of an
// event's values: the set live.Param accepts, which are predeclared types
// and so carry no package and no star.
func bindable(typ gosrc.TypeRef) bool {
	if typ.Pointer || typ.Pkg != "" {
		return false
	}
	switch typ.Name {
	case "string", "int", "int64", "float64", "bool":
		return true
	}
	return false
}

// parses reports whether a phx-value literal reads as the parameter's
// type, the way live.Param will read it at click time.
func parses(value string, typ gosrc.TypeRef) error {
	var err error
	switch typ.Name {
	case "int":
		_, err = strconv.Atoi(value)
	case "int64":
		_, err = strconv.ParseInt(value, 10, 64)
	case "float64":
		_, err = strconv.ParseFloat(value, 64)
	case "bool":
		_, err = strconv.ParseBool(value)
	}
	return err
}

// checkHandlerRef checks a target against the method it names, when
// the scan saw that method: the method takes lv first, and each parameter
// after it has a type livegen binds, a value on the element, and a literal
// that reads as the type. An expression gets a witness for the parameter's
// type instead, and two handlers that take one value as different types
// are refused. A method the scan did not see gets no check; the compiler
// checks the call.
func (s stateType) checkHandlerRef(r handlerRef, at sourceElement, witnesses map[int]witness) error {
	sig, found := s.Method(r.method)
	if !found {
		return nil
	}
	if len(sig.Params) == 0 || sig.Params[0].Type != ctxType {
		return fmt.Errorf("%s: the first parameter must be lv live.Ctx", r.method)
	}
	for _, p := range sig.Params[1:] {
		if !bindable(p.Type) {
			return fmt.Errorf("%s: parameter %s has type %s, which livegen cannot bind", r.method, p.Name, p.Type.Text)
		}
		v, ok := at.values[p.Name]
		if !ok {
			return fmt.Errorf("<%s>: %s wants phx-value-%s", at.name, r.method, p.Name)
		}
		if !v.dynamic() {
			if err := parses(v.literal, p.Type); err != nil {
				return fmt.Errorf("<%s phx-value-%s=%q>: %s wants %s", at.name, p.Name, v.literal, r.method, p.Type.Text)
			}
			continue
		}
		if w, ok := witnesses[v.slot]; ok && w.typ != p.Type {
			return fmt.Errorf("<%s phx-value-%s={ %s }>: %s wants %s, %s wants %s", at.name, p.Name, v.expr, w.method, w.typ.Text, r.method, p.Type.Text)
		}
		witnesses[v.slot] = newWitness(p, r.method)
	}
	return nil
}

// checkSourceElement reports a value none of the element's handlers
// takes, once the scan has seen them all. While one of them is unseen,
// nothing says what it takes, and the element's values go unchecked.
func (s stateType) checkSourceElement(at sourceElement) error {
	taken := map[string]bool{}
	for _, r := range at.targets {
		sig, found := s.Method(r.method)
		if !found {
			return nil
		}
		for _, p := range sig.Params[min(1, len(sig.Params)):] {
			taken[p.Name] = true
		}
	}
	keys := make([]string, 0, len(at.values))
	for k := range at.values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !taken[k] {
			return fmt.Errorf("<%s>: no handler takes phx-value-%s", at.name, k)
		}
	}
	return nil
}

// witness is what the tree rendering function wraps a phx-value
// expression in: live.Arg for the parameter's type, so the compiler
// refuses an expression of another type. The method is the parameter's,
// named when two handlers disagree.
type witness struct {
	typ    gosrc.TypeRef
	method string
}

// newWitness is the witness for a parameter of a method.
func newWitness(p gosrc.Param, method string) witness {
	return witness{typ: p.Type, method: method}
}

// wrap puts the expression inside live.Arg, between the markers of two
// line directives: at, the expression's place in the template, and back,
// the return to the generated file.
func (w witness) wrap(expr string, at, back lineDirective) string {
	return fmt.Sprintf("live.Arg[%s](%s%s%s)", w.typ.Text, at.marker(), expr, back.marker())
}

// checkSources checks every source element against the state type, and
// reports what the generated code takes from them: the handler names,
// sorted, and the witness for each phx-value expression, keyed by slot.
func (s stateType) checkSources(recv string, sources []sourceElement) ([]string, map[int]witness, error) {
	witnesses := map[int]witness{}
	seen := map[string]bool{}
	var names []string
	for _, at := range sources {
		for _, r := range at.targets {
			if r.receiver != recv {
				return nil, nil, fmt.Errorf("live.On(%s.%s): want a method of %s, the state parameter", r.receiver, r.method, recv)
			}
			if err := s.checkHandlerRef(r, at, witnesses); err != nil {
				return nil, nil, err
			}
			if !seen[r.method] {
				seen[r.method] = true
				names = append(names, r.method)
			}
		}
		if err := s.checkSourceElement(at); err != nil {
			return nil, nil, err
		}
	}
	sort.Strings(names)
	return names, witnesses, nil
}
