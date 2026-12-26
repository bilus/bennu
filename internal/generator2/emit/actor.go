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

// Proxies returns one proxy file per Go file that declares actors, with a Ref type for each actor.
func Proxies(actors []info.Actor) ([]Output, error) {
	var paths []string
	byPath := map[string][]info.Actor{}
	for _, a := range actors {
		if !slices.Contains(paths, a.Path()) {
			paths = append(paths, a.Path())
		}
		byPath[a.Path()] = append(byPath[a.Path()], a)
	}
	outs := make([]Output, 0, len(paths))
	for _, path := range paths {
		w := newCodeEmitter(path)
		names := map[string]string{} // the path of each import by the name that the file gives it
		for _, a := range byPath[path] {
			w.emitRef(a.Name(), xslices.Map(a.Handlers(), newRefMethod))
			for _, h := range a.Handlers() {
				w.useImport(livegenImport)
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
		}
		text, err := format.Source(w.source("package " + byPath[path][0].PackageName()))
		if err != nil {
			return nil, fmt.Errorf("internal error: format the proxy file of %s: %w", path, err)
		}
		outs = append(outs, Output{path: ProxyPath(path), text: text})
	}
	return outs, nil
}

// packageName finds each name before a dot in the source of a type, such as time in time.Duration.
var packageName = regexp.MustCompile(`([\pL_][\pL\pN_]*)\.`)

// refMethod is the text of one handler's method on a Ref type.
type refMethod struct {
	name   string
	params string // the parameter list, with the Ctx first
	args   string // the arguments of the runtime's call
	reply  string // the type of the reply; empty without one
	queued bool
}

// newRefMethod returns the method that reaches the handler.
// It keeps the handler's parameter names unless one is blank, or taken by the method's own names or by a package in its types.
//
//	Add(lv bennu.Ctx, n int)     lv bennu.Ctx, n int
//	Add(bennu.Ctx, int)          lv bennu.Ctx, arg1 int
func newRefMethod(h info.ActorHandler) refMethod {
	args := h.Args()
	taken := []string{"", "_", "lv", "ref", "err", "livegen"}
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
	m := refMethod{name: h.Name(), params: "lv " + h.Ctx().Type().String(), args: fmt.Sprintf("lv, ref.Key, %q", h.Name()), reply: "", queued: h.IsQueued()}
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
