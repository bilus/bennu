package emit

import (
	"cmp"
	"fmt"
	"go/format"
	pathpkg "path"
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
	qudyMu.Lock()
	defer qudyMu.Unlock()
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
				w.emitRef(a.Name(), a.RefName(), info.RefPIDField, info.RefNameField, info.RefersToMethod, xslices.Map(a.Handlers(), func(h info.ActorHandler) proxyMethod { return newRefMethod(h, a.Name()) }))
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
			w.emitTopic(t.Name(), t.ProxyName(), ctx, xslices.Map(t.Handlers(), newTopicMethod))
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

// proxyMethod is the text of one handler's method on a Ref or a Topic type.
type proxyMethod struct {
	name     string
	receiver string // the receiver's name
	params   string // the parameter list, with the Ctx first
	args     string // the arguments of the runtime's call
	reply    string // the type of the reply; empty without one
	err      string // the name of the error inside the method
	cast     string // the name of the method that does not wait; empty for a handler with a result
}

// newRefMethod returns the method of the actor's Ref that reaches the handler.
func newRefMethod(h info.ActorHandler, actor string) proxyMethod {
	return newProxyMethod(h, "ref", func(ref string) string {
		return fmt.Sprintf("livegen.NewActorAddress[%s](%s.%s, %s.%s)", actor, ref, info.RefPIDField, ref, info.RefNameField)
	})
}

// newTopicMethod returns the method of a Topic that reaches the handler.
func newTopicMethod(h info.ActorHandler) proxyMethod {
	return newProxyMethod(h, "topic", func(topic string) string { return topic + ".Name" })
}

// newProxyMethod returns the method that reaches the handler at the address that a receiver of the name holds.
// Every name inside the method is generated, so none hides a type or a package of the handler's signature.
//
//	Add(lv bennu.Ctx, n int)     lv_qd2 bennu.Ctx, n_qd3 int
//	Add(bennu.Ctx, int)          lv_qd2 bennu.Ctx, arg_qd3 int
func newProxyMethod(h info.ActorHandler, receiver string, address func(receiver string) string) proxyMethod {
	defer qudyScope()()
	receiver, lv := qudyGensym(receiver), qudyGensym("lv")
	m := proxyMethod{name: h.Name(), receiver: receiver, params: lv + " " + h.Ctx().Type().String(), args: fmt.Sprintf("%s, %s, %q", lv, address(receiver), h.Name()), reply: "", err: "", cast: ""}
	for _, a := range h.Args() {
		name := a.Name()
		if name == "" || name == "_" {
			name = "arg"
		}
		name = qudyGensym(name)
		m.params += ", " + name + " " + a.Type().String()
		m.args += ", " + name
	}
	m.err = qudyGensym("err")
	if reply, ok := h.Reply(); ok {
		m.reply = reply.String()
	}
	if cast, ok := h.CastName(); ok {
		m.cast = cast
	}
	return m
}
