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

	"github.com/bilus/bennu/internal/engine"
	"github.com/bilus/bennu/internal/interpreter"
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
	o := appOptions{assetsPath: "/assets", socketPath: "/live", bus: bus.Local(), registry: bus.LocalRegistry(), pageHandlerTimeout: time.Minute}
	for _, opt := range opts {
		opt(&o)
	}
	if o.secret == nil {
		// Without WithSessionSecret the tokens last as long as this App.
		o.secret = make([]byte, minSecretLen)
		// crypto/rand.Read is documented never to fail.
		_, _ = rand.Read(o.secret)
	}
	e, err := engine.New(o.secret, sessionMaxAge, o.bus, o.registry, o.pageHandlerTimeout,
		engine.EventSinks{Log: o.eventLog, Devtools: o.devtools != nil, GlobalViewDebugEvents: o.globalViewDebugEvents})
	if err != nil {
		return App{}, fmt.Errorf("bennu: %w", err)
	}
	app := App{
		engine:     e,
		assetsPath: o.assetsPath,
		socketPath: o.socketPath,
	}
	if o.devtools != nil {
		app.engine.RegisterDevTools(devtoolsName, o.devtools)
	}
	return app, nil
}

// minSecretLen is the output size of HMAC-SHA256, which signs the tokens.
const minSecretLen = 32

// appOptions collects the settings before NewApp constructs the application.
type appOptions struct {
	devtools   interpreter.View //exhaustruct:optional nil without WithDevTools
	secret     []byte           //exhaustruct:optional nil without WithSessionSecret
	bus        bus.Bus          // bus.Local() without WithBus
	registry   bus.Registry     // bus.LocalRegistry() without WithRegistry
	assetsPath string
	socketPath string

	pageHandlerTimeout    time.Duration
	eventLog              *slog.Logger //exhaustruct:optional nil without WithEventLog
	globalViewDebugEvents bool         //exhaustruct:optional set by WithGlobalViewDebugEvents
}

// AppOption applies an application setting.
type AppOption func(*appOptions)

// devtoolsName identifies the devtools view in signed tokens.
const devtoolsName = "devtools"

// WithDevTools installs a development view alongside every page.
// *T needs the methods OnWarn(Ctx, []Warning) and OnDown(Ctx, *CrashReport).
// The report is nil when the page ends without a crash.
func WithDevTools[T any](render func(lv Ctx, state *T) (*tree.Tree, error), factory func() (*T, error)) AppOption {
	return func(o *appOptions) {
		o.devtools = devtoolsView{newView(devtoolsName, reflect.TypeFor[*T](),
			func(lv Ctx, state any) (*tree.Tree, error) { return render(lv, state.(*T)) },
			func() (any, error) { return factory() })}
	}
}

// WithGlobalViewDebugEvents sends warnings, crash reports and events for devtools to all nodes. Use it only in development.
//
// Without it they stay on their node. Set it on every node, and devtools also
// shows the events of actors on other nodes. The bus then carries form values,
// arguments and the state of a crashed page.
func WithGlobalViewDebugEvents() AppOption {
	return func(o *appOptions) { o.globalViewDebugEvents = true }
}

// WithSessionSecret sets the secret that signs session tokens. It panics under 32 bytes.
func WithSessionSecret(secret []byte) AppOption {
	if len(secret) < minSecretLen {
		panic(fmt.Sprintf("bennu: session secret has %d bytes, need at least %d", len(secret), minSecretLen))
	}
	secret = bytes.Clone(secret)
	return func(o *appOptions) { o.secret = secret }
}

// WithPageHandlerTimeout limits the run of a page's handler: 60 seconds by default, 0 for none.
//
// After d, Bennu cancels the page's lv. Once the handler returns, the page
// ends and the browser joins again with a new state. Actors have no such limit.
func WithPageHandlerTimeout(d time.Duration) AppOption {
	return func(o *appOptions) { o.pageHandlerTimeout = d }
}

// WithEventLog logs the events of pages and the messages of actors to logger, at DEBUG, or at ERROR for a failure.
//
// A client value shows as [redacted] when its key contains password, secret
// or token. The log can still show a secret in an error's text, in the input
// of a key event such as phx-keyup, or in an argument or a reply of a
// message. Implement [slog.LogValuer] on that type to hide it.
func WithEventLog(logger *slog.Logger) AppOption {
	return func(o *appOptions) { o.eventLog = logger }
}

// WithAssetsPath sets the path of the client bundles. It panics for a malformed path.
func WithAssetsPath(path string) AppOption {
	mustBeMountPath("assets", path)
	return func(o *appOptions) { o.assetsPath = path }
}

// WithSocketPath sets the path of the pages' socket. It panics for a malformed path.
func WithSocketPath(path string) AppOption {
	mustBeMountPath("socket", path)
	return func(o *appOptions) { o.socketPath = path }
}

// Stop ends the app's actors and the connections of its pages; call it before the program exits.
//
// The actors' names are free for other replicas at once. A browser connects
// again by itself, to another replica behind a load balancer. Stop cancels
// the lv of running methods. It waits 5 seconds at most for the views, whose
// OnUnmount can still call actors, and then 5 seconds at most for the actors.
// Its error names each view and actor that still runs then. A later Spawn
// returns an error.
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
