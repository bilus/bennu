// Code generated from BOOK.org by make tangle. DO NOT EDIT.

// Package bennu serves live pages. A group of pages shares one App, and
// its methods return the http.Handlers for a server's mux.
//
// The browser draws the page from its HTML before the script connects.
// Until then, the client drops events such as clicks on elements with
// phx-click. It does not send them later.
//
// The page's root element has the data-phx-main attribute. When the page
// connects, the client adds the phx-connected class to that element.
// The client removes the class when the connection is lost.
//
// A stylesheet can disable controls until the page connects. Before the
// script runs, the root element has no class. A selector for phx-loading
// would miss it. Select the root element when it lacks phx-connected.
// You can put this rule in a style element in the page's template.
//
//	[data-phx-main]:not(.phx-connected) [phx-click] {
//		pointer-events: none;
//		opacity: 0.5;
//	}
package bennu

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/bilus/bennu/internal/appoptions"
	"github.com/bilus/bennu/internal/engine"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/pkg/bus"
)

// App holds the shared configuration and view registry for live pages.
type App struct {
	engine     *engine.Engine // runs views and signs and verifies view tokens
	assetsPath string         // where Assets serves the client bundles, as the pages name it
	socketPath string         // the socket's address, as the pages give it to the client
}

// NewApp creates an [App] and applies opts.
//
// It returns the error of a bus that refuses to serve the application.
func NewApp(opts ...AppOption) (App, error) {
	o := appoptions.Options{AssetsPath: "/assets", SocketPath: "/live", Bus: bus.Local(), Registry: bus.LocalRegistry(), PageHandlerTimeout: time.Minute}
	for _, opt := range opts {
		opt(&o)
	}
	if o.Secret == nil {
		// Without WithSessionSecret the tokens last as long as this App.
		o.Secret = make([]byte, minSecretLen)
		// crypto/rand.Read is documented never to fail.
		_, _ = rand.Read(o.Secret)
	}
	e, err := engine.New(o.Secret, sessionMaxAge, o.Bus, o.Registry, o.PageHandlerTimeout,
		engine.EventSinks{Log: o.EventLog, Devtools: o.DevtoolsEvents})
	if err != nil {
		return App{}, fmt.Errorf("bennu: %w", err)
	}
	app := App{
		engine:     e,
		assetsPath: o.AssetsPath,
		socketPath: o.SocketPath,
	}
	if o.Devtools != nil {
		app.engine.RegisterDevTools(devtoolsName, o.Devtools)
	}
	return app, nil
}

// minSecretLen is the output size of HMAC-SHA256, which signs the tokens.
const minSecretLen = 32

// AppOption applies an application setting.
type AppOption func(*appoptions.Options)

// devtoolsName identifies the devtools view in signed tokens.
const devtoolsName = "devtools"

// WithDevTools installs a development view alongside every page.
// *T needs the methods OnWarn(Ctx, []Warning) and OnDown(Ctx, *CrashReport).
// The report is nil when the page ends without a crash.
func WithDevTools[T any](render func(lv Ctx, state *T) (*tree.Tree, error), mount func(Params) (*T, error)) AppOption {
	return func(o *appoptions.Options) {
		o.DevtoolsEvents = false // an earlier option can have set it for another view
		o.Devtools = newView(devtoolsName, reflect.TypeFor[*T](),
			func(lv Ctx, state any) (*tree.Tree, error) { return render(lv, state.(*T)) },
			func(p Params) (any, error) { return mount(p) })
	}
}

// WithSessionSecret sets the secret that signs session tokens. It panics under 32 bytes.
func WithSessionSecret(secret []byte) AppOption {
	if len(secret) < minSecretLen {
		panic(fmt.Sprintf("bennu: session secret has %d bytes, need at least %d", len(secret), minSecretLen))
	}
	secret = bytes.Clone(secret)
	return func(o *appoptions.Options) { o.Secret = secret }
}

// WithPageHandlerTimeout limits the run of a page's handler: 60 seconds by default, 0 for none.
//
// After d, Bennu cancels the page's lv. Once the handler returns, the page
// ends and the browser joins again with a new state. Actors have no such limit.
func WithPageHandlerTimeout(d time.Duration) AppOption {
	return func(o *appoptions.Options) { o.PageHandlerTimeout = d }
}

// WithEventLog logs the events of pages and the messages of actors to logger, at DEBUG, or at ERROR for a failure.
//
// A client value shows as [redacted] when its key contains password, secret
// or token. The log can still show a secret in an error's text, in the input
// of a key event such as phx-keyup, or in an argument or a reply of a
// message. Implement [slog.LogValuer] on that type to hide it.
func WithEventLog(logger *slog.Logger) AppOption {
	return func(o *appoptions.Options) { o.EventLog = logger }
}

// WithAssetsPath sets the path of the client bundles. It panics for a malformed path.
func WithAssetsPath(path string) AppOption {
	mustBeMountPath("assets", path)
	return func(o *appoptions.Options) { o.AssetsPath = path }
}

// WithSocketPath sets the path of the pages' socket. It panics for a malformed path.
func WithSocketPath(path string) AppOption {
	mustBeMountPath("socket", path)
	return func(o *appoptions.Options) { o.SocketPath = path }
}

// Stop ends the app's actors and the connections of its pages; call it before the program exits.
//
// The actors' names are free for other replicas at once. A browser connects
// again by itself, to another replica behind a load balancer. Stop cancels
// the lv of running actor methods and waits 5 seconds for them at most; its
// error names the actors that still run then. A later Spawn returns an error.
func (app App) Stop() error {
	if err := app.engine.Stop(); err != nil {
		return fmt.Errorf("bennu: %w", err)
	}
	return nil
}

// Ctx returns a context outside any view, for calls to actors from other code.
func (app App) Ctx(ctx context.Context) Ctx { return app.engine.Ctx(ctx) }

// Assets serves the embedded client bundles and the pattern to mount
// them under: mux.Handle(app.Assets()). A request for
// /assets/phoenix.min.js returns the pinned phoenix build, or for the
// same file under the path of WithAssetsPath.
func (app App) Assets() (string, http.Handler) {
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		// the embedded tree always contains assets/
		panic(err)
	}
	prefix := app.assetsPath + "/"
	return "GET " + prefix, http.StripPrefix(prefix, http.FileServer(http.FS(sub)))
}

// mustBeMountPath panics unless the path starts with a slash and does not
// end with one, so a pattern and an address can both be built from it.
func mustBeMountPath(setting, path string) {
	if !strings.HasPrefix(path, "/") || strings.HasSuffix(path, "/") {
		panic(fmt.Sprintf("bennu: %s path %q must start with a slash and not end with one", setting, path))
	}
}

// assets holds the two client bundles, compiled in from assets.
//
//go:embed assets
var assets embed.FS
