package typecheck_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/bilus/bennu/internal/generator2/info/internal/typecheck"
	"github.com/bilus/bennu/internal/generator2/internal/generr"
)

func TestDefinitions_LookupExpression(t *testing.T) {
	decls, _, trees := runTypeCheck(t, map[string]string{
		"state.go":   "package main\n\ntype Counter struct{ Count int }\n",
		"page.templ": "package main\n\ntempl page(c *Counter) {\n\t<p>{ c.Count }</p>\n}\n",
	})
	defs, err := decls.ParseDefinitions()
	if err != nil {
		t.Fatal(err)
	}
	var text *parser.StringExpression
	for _, n := range findTemplate(t, trees["page.templ"], "page").Children {
		if el, ok := n.(*parser.Element); ok {
			text = el.Children[0].(*parser.StringExpression)
		}
	}
	checked := lookupExpression(t, defs, &text.Expression)
	if checked.Type.Fragment != "int" {
		t.Errorf("got the type %s, want int", checked.Type.Fragment)
	}
}

func TestDefinitions_Err(t *testing.T) {
	const state = "package main\n\ntype Counter struct{ Count int }\n"
	cases := []struct {
		name  string
		templ string // page.templ after its package clause
		want  string // the error with each path relative to the module
	}{
		{
			name:  "an undefined field",
			templ: "templ page(c *Counter) {\n\t<p>{ c.Missing }</p>\n}\n",
			want:  "page.templ:4:9: c.Missing undefined (type *Counter has no field or method Missing)",
		},
		{
			name:  "two mistakes keep the order of the file",
			templ: "templ page(c *Counter) {\n\t<p>{ c.Missing }</p>\n\t<p>{ other }</p>\n}\n",
			want:  "page.templ:4:9: c.Missing undefined (type *Counter has no field or method Missing)\npage.templ:5:7: undefined: other",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			decls, dir, _ := runTypeCheck(t, map[string]string{"state.go": state, "page.templ": "package main\n\n" + c.templ})
			_, err := decls.ParseDefinitions()
			got := ""
			if err != nil {
				got = generr.RelativePaths(dir, err).Error()
			}
			if got != c.want {
				t.Errorf("got the error\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

// handlerPage is a module with a page that holds a text expression and a
// handler, and returns the page's two expressions with the definitions.
func handlerPage(t *testing.T, state, handler string) (defs *typecheck.Definitions, text, attr *parser.Expression) {
	t.Helper()
	const head = "package main\n\nimport \"github.com/bilus/bennu\"\n\n"
	templ := head + "templ page(lv bennu.Ctx, c *Counter) {\n\t<p>{ c.Count }</p>\n\t<button phx-click={ " + handler + " }>+</button>\n}\n"
	decls, _, trees := runTypeCheck(t, map[string]string{"state.go": head + state, "page.templ": templ})
	defs, err := decls.ParseDefinitions()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range findTemplate(t, trees["page.templ"], "page").Children {
		el, ok := n.(*parser.Element)
		if !ok {
			continue
		}
		if el.Name == "p" {
			text = &el.Children[0].(*parser.StringExpression).Expression
		} else {
			attr = &el.Attributes[0].(*parser.ExpressionAttribute).Expression
		}
	}
	return defs, text, attr
}

func TestDefinitions_LookupExpression_Func(t *testing.T) {
	defs, text, attr := handlerPage(t, "type Counter struct{ Count int }\n\nfunc (c *Counter) Inc(lv bennu.Ctx) { c.Count++ }\n", "c.Inc")

	field := lookupExpression(t, defs, text)
	if field.Func != nil {
		t.Errorf("a field's expression names the function %s", field.Func.Name)
	}

	method := lookupExpression(t, defs, attr)
	decl := method.Func
	if decl == nil {
		t.Fatal("a method's expression names no function")
	}
	if decl.IsTempl {
		t.Error("the declaration of a method is marked as a template")
	}
	if decl.Name != "Inc" || decl.Receiver == nil || decl.Receiver.Type.Fragment != "*Counter" || len(decl.Params) != 1 || decl.Params[0].Type.Fragment != "bennu.Ctx" {
		t.Errorf("got the declaration %+v, want Inc of *Counter with one parameter bennu.Ctx", *decl)
	}
}

func TestDefinitions_LookupExpression_HandlerCall(t *testing.T) {
	const state = "type Counter struct{ Count int }\n\nfunc (c *Counter) Add(lv bennu.Ctx, n int) { c.Count += n }\n\nfunc (c *Counter) Name() string { return \"inc\" }\n"
	cases := []struct {
		name    string
		handler string
		want    string // the type as Go writes it
	}{
		{name: "a call without a value", handler: "c.Add(lv, 5)", want: "()"},
		{name: "a call with a value", handler: "c.Name()", want: "string"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			defs, _, attr := handlerPage(t, state, c.handler)
			checked := lookupExpression(t, defs, attr)
			if checked.Type.Fragment != c.want {
				t.Errorf("got the type %s, want %s", checked.Type.Fragment, c.want)
			}
		})
	}
}

func TestDefinitions_LookupExpression_Method(t *testing.T) {
	const state = "type Counter struct {\n\tCount   int\n\tOther   Other\n\tOnClick func(bennu.Ctx)\n}\n\nfunc (c *Counter) Inc(lv bennu.Ctx) { c.Count++ }\n\nfunc (c *Counter) Add(lv bennu.Ctx, n int) { c.Count += n }\n\ntype Other struct{ N int }\n\nfunc (o *Other) Inc(lv bennu.Ctx) { o.N++ }\n\nvar other = &Counter{}\n"
	cases := []struct {
		name    string
		handler string
		want    string // the form, receiver, method, method value and arguments; =p marks the parameter p, <p a field below p
	}{
		{name: "a method of the state", handler: "c.Inc", want: `value c=c Inc "c.Inc"`},
		{name: "a method with its receiver in parentheses", handler: "(c).Inc", want: `value (c)=c Inc "(c).Inc"`},
		{name: "a method of the dereferenced state", handler: "(*c).Inc", want: `value (*c)=c Inc "(*c).Inc"`},
		{name: "a call with the Ctx", handler: "c.Inc(lv)", want: `call c=c Inc "c.Inc" [lv=lv]`},
		{name: "a call with another argument than a parameter", handler: `c.Inc(lv.WithID("x"))`, want: `call c=c Inc "c.Inc" [lv.WithID("x")]`},
		{name: "a call with two arguments", handler: "c.Add(lv, c.Count + 5)", want: `call c=c Add "c.Add" [lv=lv, c.Count + 5]`},
		{name: "a method of a field", handler: "c.Other.Inc", want: `value c.Other<c Inc "c.Other.Inc"`},
		{name: "a method of a global variable", handler: "other.Inc", want: `value other Inc "other.Inc"`},
		{name: "a method of the Ctx", handler: "lv.ID", want: `value lv=lv ID "lv.ID"`},
		{name: "a field", handler: "c.Count", want: ""},
		{name: "a field of a function type", handler: "c.OnClick", want: ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			defs, _, attr := handlerPage(t, state, c.handler)
			checked := lookupExpression(t, defs, attr)
			if got := methodText(checked.MethodValue, checked.MethodCall); got != c.want {
				t.Fatalf("got the method %s, want %s", got, c.want)
			}
		})
	}
}

func TestMethodValue_IsVariadic(t *testing.T) {
	const state = "type Counter struct{ Count int }\n\nfunc (c *Counter) Inc(lv bennu.Ctx) { c.Count++ }\n\nfunc (c *Counter) Add(lv bennu.Ctx, ns ...int) { c.Count += len(ns) }\n"
	cases := []struct {
		name       string
		handler    string
		isVariadic bool
	}{
		{name: "a method with the Ctx alone", handler: "c.Inc", isVariadic: false},
		{name: "a method with a variadic parameter", handler: "c.Add", isVariadic: true},
		{name: "a call of a method with a variadic parameter", handler: "c.Add(lv)", isVariadic: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			defs, _, attr := handlerPage(t, state, c.handler)
			checked := lookupExpression(t, defs, attr)
			method := checked.MethodValue
			if checked.MethodCall != nil {
				method = &checked.MethodCall.Method
			}
			if method == nil {
				t.Fatalf("%s is no method", c.handler)
			}
			if got := method.IsVariadic(); got != c.isVariadic {
				t.Errorf("got variadic %t, want %t", got, c.isVariadic)
			}
		})
	}
}

func TestDefinitions_LookupExpression_templateCall(t *testing.T) {
	const head = "package main\n\nimport \"github.com/bilus/bennu\"\n\n"
	state := head + "type Cell struct{ Count int }\n\ntype Board struct{ Left Cell }\n"
	templ := head + "templ cellPanel(lv bennu.Ctx, c *Cell) {\n\t<span>{ c.Count }</span>\n}\n\ntempl page(lv bennu.Ctx, b *Board) {\n\t@cellPanel(lv, &b.Left)\n}\n"
	decls, _, trees := runTypeCheck(t, map[string]string{"state.go": state, "page.templ": templ})
	defs, err := decls.ParseDefinitions()
	if err != nil {
		t.Fatal(err)
	}
	var element *parser.TemplElementExpression
	for _, n := range findTemplate(t, trees["page.templ"], "page").Children {
		if found, ok := n.(*parser.TemplElementExpression); ok {
			element = found
		}
	}
	if element == nil {
		t.Fatal("page has no template element")
	}
	call := lookupExpression(t, defs, &element.Expression).TemplateCall
	if call == nil || len(call.Args) != 2 {
		t.Fatalf("got the call %+v, want a call with two arguments", call)
	}
	if got := call.Args[0]; got.Expr.Value != "lv" || !got.IsParam("lv") {
		t.Errorf("the first argument is %q, want the parameter lv", got.Expr.Value)
	}
	if got := call.Args[1]; got.Expr.Value != "&b.Left" || !got.IsFieldOf("b") {
		t.Errorf("the second argument is %q, want a field of the parameter b", got.Expr.Value)
	}
	for _, n := range findTemplate(t, trees["page.templ"], "cellPanel").Children {
		span, ok := n.(*parser.Element)
		if !ok {
			continue
		}
		text := &span.Children[0].(*parser.StringExpression).Expression
		if got := lookupExpression(t, defs, text).TemplateCall; got != nil {
			t.Errorf("a text expression has the template call %+v, want none", got)
		}
	}
}

func TestExpression_PointerParam(t *testing.T) {
	const state = "import \"bytes\"\n\ntype Middle struct{}\n\nfunc (m *Middle) Inc(lv bennu.Ctx) {}\n\ntype Incer interface{ Inc(lv bennu.Ctx) }\n\ntype Counter struct {\n\tCount int\n\tMid   Middle\n\tPtr   *Middle\n\tFace  Incer\n\tBuf   bytes.Buffer\n}\n"
	cases := []struct {
		name    string
		handler string
		want    string // the parameter of the method value's receiver; empty for none
	}{
		{name: "a field of a named type", handler: "c.Mid.Inc", want: "m *Middle"},
		{name: "a pointer field", handler: "c.Ptr.Inc", want: "m *Middle"},
		{name: "a field of an interface type", handler: "c.Face.Inc", want: ""},
		{name: "a field of a type of another package", handler: "c.Buf.Reset", want: ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			defs, _, attr := handlerPage(t, state, c.handler)
			value := lookupExpression(t, defs, attr).MethodValue
			if value == nil {
				t.Fatal("got no method value")
			}
			param, ok := value.Receiver.PointerParam()
			got := ""
			if ok {
				got = param.Name + " " + param.Type.Fragment
			}
			if got != c.want {
				t.Errorf("got the parameter %q, want %q", got, c.want)
			}
		})
	}
}

func TestExpression_FieldNames(t *testing.T) {
	const state = "type Counter struct {\n\tCount int\n\tMid   Middle\n}\n\ntype Middle struct{ Deep *Counter }\n\nfunc (c *Counter) Inc(lv bennu.Ctx) { c.Count++ }\n\nfunc (m *Middle) Inc(lv bennu.Ctx) {}\n"
	cases := []struct {
		name    string
		handler string
		want    []string // the field names of the method value's receiver
	}{
		{name: "a field of a field", handler: "c.Mid.Deep.Inc", want: []string{"Mid", "Deep"}},
		{name: "the address of a field in parentheses", handler: "(&c.Mid).Inc", want: []string{"Mid"}},
		{name: "the parameter itself", handler: "c.Inc", want: []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			defs, _, attr := handlerPage(t, state, c.handler)
			value := lookupExpression(t, defs, attr).MethodValue
			if value == nil {
				t.Fatal("got no method value")
			}
			if got := value.Receiver.FieldNames(); !slices.Equal(got, c.want) {
				t.Errorf("got the field names %v, want %v", got, c.want)
			}
		})
	}
}

func TestDefinitions_LookupExpression_MethodCallPlaces(t *testing.T) {
	const state = "type Counter struct{ Count int }\n\nfunc (c *Counter) Add(lv bennu.Ctx, n int) { c.Count += n }\n"
	defs, _, attr := handlerPage(t, state, "/* c */ c.Add(lv, c.Count + 5)")
	call := lookupExpression(t, defs, attr).MethodCall
	if call == nil || len(call.Args) != 2 {
		t.Fatalf("got the call %+v, want a call with two arguments", call)
	}
	parts := []struct {
		name   string
		part   parser.Expression
		text   string
		offset uint32 // the part's column after the expression's own
	}{
		{name: "the method value", part: call.Method.Expr, text: "c.Add", offset: 8},
		{name: "the receiver", part: call.Method.Receiver.Expr, text: "c", offset: 8},
		{name: "the first argument", part: call.Args[0].Expr, text: "lv", offset: 14},
		{name: "the second argument", part: call.Args[1].Expr, text: "c.Count + 5", offset: 18},
	}
	for _, p := range parts {
		if p.part.Value != p.text || p.part.Range.From.Col != attr.Range.From.Col+p.offset {
			t.Errorf("%s is %q at the column %d, want %q at the column %d", p.name, p.part.Value, p.part.Range.From.Col, p.text, attr.Range.From.Col+p.offset)
		}
	}
}

func TestDefinitions_LookupExpression_partsOfMethodCall(t *testing.T) {
	const state = "type Counter struct{ Count int }\n\nfunc (c *Counter) Add(lv bennu.Ctx, n int) { c.Count += n }\n"
	defs, _, attr := handlerPage(t, state, "c.Add(lv, c.Count + 5)")
	call := lookupExpression(t, defs, attr).MethodCall
	if call == nil || len(call.Args) != 2 {
		t.Fatalf("got the call %+v, want a call with two arguments", call)
	}
	if got := call.Method.Receiver.Type.Fragment; got != "*Counter" {
		t.Errorf("the receiver has the type %s, want *Counter", got)
	}
	if got := call.Args[0].Type; !typecheck.IsRuntimeCtx(got.Type) {
		t.Errorf("the first argument has the type %s, want bennu.Ctx", got.Fragment)
	}
	if got := call.Args[1].Type.Fragment; got != "int" {
		t.Errorf("the second argument has the type %s, want int", got)
	}

	defs, _, attr = handlerPage(t, state, "c.Add(bennu.Ctx{}, 5)")
	call = lookupExpression(t, defs, attr).MethodCall
	if call == nil || len(call.Args) != 2 {
		t.Fatalf("got the call %+v, want a call with two arguments", call)
	}
	want := []typecheck.ImportReference{{Name: "", Path: "github.com/bilus/bennu"}}
	if got := call.Args[0].Imports; !slices.Equal(got, want) {
		t.Errorf("the first argument has the imports %v, want %v", got, want)
	}
	if got := call.Args[1].Imports; len(got) != 0 {
		t.Errorf("the second argument has the imports %v, want none", got)
	}
}

func TestDefinitions_LookupExpression_HandlerCallFunc(t *testing.T) {
	defs, _, attr := handlerPage(t, "type Counter struct{ Count int }\n\nfunc (c *Counter) Inc(lv bennu.Ctx) { c.Count++ }\n", "c.Inc(lv)")
	decl := lookupExpression(t, defs, attr).Func
	if decl == nil {
		t.Fatal("a handler's call names no function")
	}
	if decl.Name != "Inc" || decl.Receiver == nil || decl.Receiver.Type.Fragment != "*Counter" || len(decl.Params) != 1 || decl.Params[0].Type.Fragment != "bennu.Ctx" {
		t.Errorf("got the declaration %+v, want Inc of *Counter with one parameter bennu.Ctx", *decl)
	}
}

// methodText writes a method value or call in the form of the cases above.
func methodText(value *typecheck.MethodValue, call *typecheck.MethodCall) string {
	form := "value"
	if call != nil {
		form, value = "call", &call.Method
	}
	if value == nil {
		return ""
	}
	text := fmt.Sprintf("%s %s %s %q", form, receiverText(value.Receiver), value.Name(), value.Expr.Value)
	if call == nil {
		return text
	}
	args := make([]string, 0, len(call.Args))
	for _, a := range call.Args {
		args = append(args, argumentText(a))
	}
	return text + " [" + strings.Join(args, ", ") + "]"
}

func receiverText(r typecheck.Expression) string {
	for _, p := range []string{"lv", "c"} {
		if r.IsParam(p) {
			return r.Expr.Value + "=" + p
		}
		if r.IsFieldOf(p) {
			return r.Expr.Value + "<" + p
		}
	}
	return r.Expr.Value
}

func argumentText(a typecheck.Expression) string {
	for _, p := range []string{"lv", "c"} {
		if a.IsParam(p) {
			return a.Expr.Value + "=" + p
		}
	}
	return a.Expr.Value
}
