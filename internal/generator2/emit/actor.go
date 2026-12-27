package emit

import (
	"cmp"
	"fmt"
	"go/format"
	pathpkg "path"
	"regexp"
	"slices"
	"strings"

	"github.com/bilus/bennu/internal/generator2/info"
	xslices "github.com/bilus/bennu/pkg/slices"
)

// ProxyPath returns the path of the proxy file of a Go file: x_proxy.go beside x.go.
//
// TODO(bilus): Generate page_bennu.go in place of page_live.go, and write the
// proxies into _bennu.go files too, so that no _proxy.go file exists. The
// generated files are then _bennu.go and _templ.go alone.
func ProxyPath(goPath string) string {
	return strings.TrimSuffix(goPath, ".go") + "_proxy.go"
}

// Proxies returns one proxy file per Go file that declares actors or topics.
func Proxies(actors []info.Actor, topics []info.Topic) ([]Output, error) {
	var paths []string
	packages := map[string]string{} // the package name of each Go file with a proxy file
	for _, a := range actors {
		if _, ok := packages[a.Path()]; !ok {
			paths = append(paths, a.Path())
		}
		packages[a.Path()] = a.PackageName()
	}
	for _, t := range topics {
		if _, ok := packages[t.Path()]; !ok {
			paths = append(paths, t.Path())
		}
		packages[t.Path()] = t.PackageName()
	}
	outs := make([]Output, 0, len(paths))
	for _, path := range paths {
		w := newCodeEmitter(path)
		var handlers []info.ActorHandler
		for _, a := range actors {
			if a.Path() == path {
				w.emitRef(a.Name(), a.RefName(), info.RefPIDField, xslices.Map(a.Handlers(), func(h info.ActorHandler) proxyMethod { return newProxyMethod(h, "ref", info.RefPIDField) }))
				handlers = append(handlers, a.Handlers()...)
			}
		}
		for _, t := range topics {
			if t.Path() != path {
				continue
			}
			if len(t.Handlers()) == 0 {
				return nil, fmt.Errorf("internal error: the topic %s has no handler", t.Name())
			}
			ctx := t.Handlers()[0].Ctx().Type().String()
			w.emitTopic(t.Name(), t.ProxyName(), ctx, xslices.Map(t.Handlers(), func(h info.ActorHandler) proxyMethod { return newProxyMethod(h, "topic", "Name") }))
			handlers = append(handlers, t.Handlers()...)
		}
		names := map[string]string{} // the path of each import by the name that the file gives it
		w.useImport(livegenImport)   // a Ref holds a livegen.PID, also without handlers
		for _, h := range handlers {
			w.useReferencedImports(h.Imports())
			for _, i := range h.Imports() {
				name := cmp.Or(i.Name(), pathpkg.Base(i.Path()))
				if other, ok := names[name]; ok && other != i.Path() {
					// TODO(bilus): Rename one import in the proxy file.
					return nil, fmt.Errorf("%s: the handlers import %s and %s by the name %s, which is not supported", path, other, i.Path(), name)
				}
				names[name] = i.Path()
			}
		}
		text, err := format.Source(w.source("package " + packages[path]))
		if err != nil {
			return nil, fmt.Errorf("internal error: format the proxy file of %s: %w", path, err)
		}
		outs = append(outs, Output{path: ProxyPath(path), text: text})
	}
	return outs, nil
}

// packageName finds each name before a dot in the source of a type, such as time in time.Duration.
var packageName = regexp.MustCompile(`([\pL_][\pL\pN_]*)\.`)

// proxyMethod is the text of one handler's method on a Ref or a Topic type.
type proxyMethod struct {
	name   string
	params string // the parameter list, with the Ctx first
	args   string // the arguments of the runtime's call
	reply  string // the type of the reply; empty without one
	queued bool
}

// newProxyMethod returns the method that reaches the handler, on a receiver with the address in a field.
// It keeps the handler's parameter names unless one is blank, or taken by the method's own names or by a package in its types.
//
//	Add(lv bennu.Ctx, n int)     lv bennu.Ctx, n int
//	Add(bennu.Ctx, int)          lv bennu.Ctx, arg1 int
func newProxyMethod(h info.ActorHandler, receiver, field string) proxyMethod {
	args := h.Args()
	taken := []string{"", "_", "lv", receiver, "err", "livegen"}
	types := h.Ctx().Type().String()
	for _, a := range args {
		types += " " + a.Type().String()
	}
	if reply, ok := h.Reply(); ok {
		types += " " + reply.String()
	}
	for _, m := range packageName.FindAllStringSubmatch(types, -1) {
		taken = append(taken, m[1])
	}
	keep := !slices.ContainsFunc(args, func(a info.Param) bool { return slices.Contains(taken, a.Name()) })
	m := proxyMethod{name: h.Name(), params: "lv " + h.Ctx().Type().String(), args: fmt.Sprintf("lv, %s.%s, %q", receiver, field, h.Name()), reply: "", queued: h.IsQueued()}
	for i, a := range args {
		name := a.Name()
		if !keep {
			name = fmt.Sprintf("arg%d", i+1)
		}
		m.params += ", " + name + " " + a.Type().String()
		m.args += ", " + name
	}
	if reply, ok := h.Reply(); ok {
		m.reply = reply.String()
	}
	return m
}
