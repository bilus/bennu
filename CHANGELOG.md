# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

- bennu supports Go 1.26. There, `app.Handler` checks the types of its arguments when the program starts, and panics on a wrong one.
- `OnParams(lv bennu.Ctx, p bennu.Params) error` is a new optional method of a view. bennu calls it after `OnMount`, and again when a patch link, Back or Forward leads to another URL of the same route.
- A patch link (`data-phx-link="patch"` with `data-phx-link-state="push"` or `"replace"`) leads to another URL of the same route without a page load, such as from `/teams/red` to `/teams/blue?page=2`. The view keeps its state, and it needs `OnParams`.
- A patch link to another view, or a link with `data-phx-link="redirect"` and the same `data-phx-link-state`, starts that view over the open WebSocket, without a page load.
- `app.LiveSession("admin")` returns a named group of views, and `admin.Handler(...)` registers a view in it. A patch or redirect link to a view of another group loads the page over HTTP, and bennu logs a warning.
- `OnUnmount(lv bennu.Ctx)` is a new optional method of a view. bennu calls it when the view ends, to release what the view holds.

### Changed

- **Breaking:** `OnMount` starts a view, and `OnInit` starts an actor. Both replace `Init`. A view that embeds `bennu.Actor` can have both, and `OnInit` runs first.
- **Breaking:** Only `OnMount` and `OnParams` get the data of the request, in `bennu.Params`. An event handler that needs a value reads it from the view's state.
- **Breaking:** The browser can connect to a view with any URL of its route, for example `/teams/blue` after it loaded `/teams/red`. HTTP middleware does not check that URL, so check access to path and query values in `OnMount` and `OnParams`. The values of `WithSession` stay signed.
- **Breaking:** The browser can also connect to any other view of the same group, with the signed session values of the first page. This skips the HTTP middleware and the `WithSession` function of the other view. By default, all views are in one group. If middleware protects `/admin`, put its views into a group of their own with `app.LiveSession("admin")`, or check access in `OnMount`.
- A view whose `OnMount`, `OnParams`, `OnUnmount` or `OnInit` has a wrong signature answers with status 500. The log and devtools name the method.
- `app.Stop()` waits up to 5 seconds for the views, and then up to 5 seconds for the actors. Its error names those that still run.

To move an application from v0.2.0:

| | v0.2.0 | Now |
|---|---|---|
| Start of an actor | `func (c *Counter) Init(lv bennu.Ctx) error` | `func (c *Counter) OnInit(lv bennu.Ctx) error` |
| Start of a view | `func (v *view) Init(lv bennu.Ctx) error` | `func (v *view) OnMount(lv bennu.Ctx, p bennu.Params) error` |
| Function that creates a view's state, also for `bennu.WithDevTools` | `func(p bennu.Params) (*T, error)` | `func() (*T, error)` |
| Data of the request | `lv.URL`, `lv.PathValue("id")`, `lv.Session("user")` | `p.URL`, `p.PathValue("id")`, `p.Session("user")` |
| Crash of the first response | `lv.LookupCrash()` | `p.LookupCrash()` |
| Open connection | `p.Connected()` | `lv.Connected()` |
| `NewCtx` | `bennu.NewCtx(ctx, pattern, url, session, connected)` | `bennu.NewCtx(ctx, connected)` |
| `NewParams` | `bennu.NewParams(pattern, url, session, connected)` | `bennu.NewParams(pattern, url, session)` |

### Fixed

- `PathValue` decodes an escaped slash, as `http.Request.PathValue` does: with the pattern `/teams/{name}`, `/teams/red%2Fblue` gives `red/blue`. It gave `red` before. The value of a `{path...}` wildcard keeps its last slash.

## [0.2.0] - 2027-01-01

### Added

- The Events tab of devtools shows the PID of each event, and its full name and start time in the details.
- Pause in the Events tab of devtools keeps the list as it is and counts the new events.

### Changed

- The Events tab of devtools keeps the last 1,000 events; it kept 100 before.

## [0.1.0] - 2027-01-01

### Added

- `bennu.Actor`: embed it in a struct to make the struct an actor with message handlers.
- `bennu.Topic`: embed it in an interface to declare a typed topic for broadcasts.
- The `bennu` command writes `<file>_proxy.go` with a `<Struct>Ref` per actor and an `<Interface>Topic` per topic.
- `<Struct>Ref{PID: pid}.Method(lv, args)` calls the actor that runs as that process and waits for the method.
- `<Struct>Ref{PID: pid}.CastMethod(lv, args)` queues a method without a result and returns before it runs.
- A call or cast to a PID without a process returns `bennu.ErrNoProcess`.
- A call whose method or arguments the process does not take returns `bennu.ErrBadCall`, on every node.
- `test.AssertEventually(t, cond, msg...)` fails a test unless the condition turns true within 2 seconds.
- A cast or call through a Ref with a view's PID runs the method on the view's state and redraws the view.
- A call to a view returns the method's result; the method's error goes to the caller and the view goes on.
- `<Interface>Topic{Name: name}.Method(lv, args)` broadcasts to the topic's subscribers.
- `<Interface>Topic{Name: name}.Subscribe(lv, state)` in `Init` subscribes a view or actor whose state embeds `bennu.Actor`.
- `PID()` of a struct that embeds `bennu.Actor` returns its running process, zero before it runs.
- `bennu.Spawn(lv, factory)` starts an actor from `func() (*T, error)` and returns its Ref, such as `CounterRef`, after `Init`.
- A cast to an actor inside its `Init` returns at once; the method runs after `Init`.
- A call waits 5 seconds for its reply; `lv.WithActorCallTimeout(d)` returns a context with another wait.
- A view redraws after a topic's message runs a method of its state.
- `App.Ctx(ctx)` returns a context for calls and broadcasts from code outside a view.
- A view's state may define `Init(lv bennu.Ctx) error`, which runs after each mount.
- An actor may define `Init(lv bennu.Ctx) error`, which runs once after its factory; a Ref has no `Init`.
- `bennu.Spawn` and `bennu.SpawnNamed` refuse, at compile time, an actor whose `Init` has another signature.
- `Ref()` of an actor returns the Ref of its own process, zero before it runs.
- `bennu.Params` holds a mount's request data: `PathValue`, `Session`, `URL` and `Connected`.
- `bennu.SpawnNamed(lv, factory, name)` starts one actor per name and returns its Ref and `true`.
- A later `SpawnNamed` of the name returns the running actor's Ref and `false`; its factory does not run.
- `bennu.Whereis[CounterRef](lv, name)` returns the Ref of the Counter registered under the name, and `false` for a free name.
- `CounterRef{Name: "1"}` reaches whichever Counter is registered under the name at each call.
- In a Ref with a `PID` and a `Name`, the name decides; a free name returns `bennu.ErrNoProcess`.
- The Refs of `SpawnNamed` and `Whereis` hold the name, so they reach the actor's successor after a restart.
- `CounterRef{PID: ref.PID}` reaches that one process alone.
- An actor cannot have a method `Name(lv bennu.Ctx, ...)`, since its Ref has a field of that name.
- Each actor type has its own names: a `Counter` and a `Timer` can both run under `"1"`.
- `bennu.Kill(lv, pid)` ends an actor after its running method; waiting callers get `bennu.ErrNoProcess`.
- `bennu.Kill` cancels the `lv` of the actor's methods, so I/O that takes `lv` as its context ends early.
- An actor's name is free again once the actor has ended.
- `app.Stop()` ends the actors and the pages' connections and frees the names; call it before the program exits.
- `app.Stop()` waits 5 seconds for running methods; its error names the actors that still run then.
- After `app.Stop()`, `bennu.Spawn` and `bennu.SpawnNamed` return an error.
- `bennu.WithRegistry(r)` keeps the names in a `bus.Registry`; `bus.LocalRegistry()`, the default, serves one process.
- `bus.NetworkRegistry(store)` gives a name to one actor among all processes; bennu-nats has a store, `NewRegistryStore`.
- `bus.WithRefresh(d)` sets how often a process renews its record in the store; the default is 5 seconds.
- A process that crashed frees its actors' names once its record in the store expires.
- `bus.RegistryStore` is the interface for a store of your own.
- An actor that loses its name gets `OnActorNameConflict(lv, bennu.ActorNameConflict)`, which ends it by default.
- An actor's own `OnActorNameConflict` method replaces the default; `SpawnNamed` refuses another signature at compile time.
- The `counters-actors` example keeps each count in an actor that views find by name.
- `bennu.NewParams(pattern, url, session, connected)` creates `Params`, so a test can call a mount.
- `bennu.WithBus(b)` makes a topic's broadcasts reach the subscribers in every process on the bus.
- `bus.Network(transport)` in `bennu/pkg/bus` sends broadcasts as JSON over a `bus.Transport`, such as NATS.
- A broadcast's arguments must have a JSON form on such a bus.
- A `bennu.PID` names its node, so it stays valid in a message to another process.
- With `bennu.WithBus`, a Ref calls or casts to an actor or view that runs in another process.
- Arguments and the result of a call to another process must have a JSON form.
- An error from another process keeps its text; `errors.Is` matches `bennu.ErrNoProcess`, `bennu.ErrBadCall` and the context's errors alone.
- A call to a process whose program has stopped returns `context.DeadlineExceeded` after the call's wait.
- A cast to another process returns nil once the bus took the message.
- `test.NewTransport()` and its `Peer()` connect several apps inside one test.
- `registry.NewStore()` in `bennu/test/registry` shares names between several apps inside one test.
- `bennu.WithPageHandlerTimeout(d)` limits each handler of a page: 60 seconds by default, 0 for no limit.
- The example `examples/counters-nats` runs two replicas that share counters over NATS.
- The example `examples/counter-nats-actors` runs each counter as one actor in a cluster of three replicas.
- `bennu.WithEventLog(logger)` logs each page's joins and client events, and each message that a page or an actor handles.
- An entry has the event's id and, where they exist, its cause, origin, values or arguments, durations and error.
- The event log writes at DEBUG, and at ERROR for a failure.
- A call to a page's method logs neither its reply nor its returned error, which go to the caller alone.
- The event log hides a browser's value when its key contains `password`, `secret` or `token`.
- An argument or an actor's reply that implements `slog.LogValuer` appears in the event log as its log value.
- Devtools has an Events tab with the last 100 events of the page and its actors.
- `bennu.WithGlobalViewDebugEvents()` sends the warnings, crash reports and events for devtools to all nodes; use it only in development.
- The Events tab filters by name, shows errors only, expands an event to its details and clears the list.

### Changed

- **Breaking:** `bennu.PID` is a struct with `Node` and `ID`; it was a number before.
- **Breaking:** `bennu.NewApp(opts...)` returns `(App, error)`; the error comes from a bus that refuses to serve the application.
- **Breaking:** a mount is `func(bennu.Params) (*T, error)`; it took `bennu.Ctx` before.
- **Breaking:** a mount only builds the state; load data, call actors, subscribe and warn in `Init`.
- **Breaking:** `bennu.WithDevTools` takes a mount with the new signature.
- **Breaking:** the state of a custom devtools view needs the methods `OnWarn(bennu.Ctx, []bennu.Warning)` and `OnDown(bennu.Ctx, *bennu.CrashReport)`.
- The crash report of devtools appears above its open panel; it covered the panel before.
- **Breaking:** `<Interface>Topic{Name: name}.Method(lv, args)` returns `error` alone; it returned a subscriber count before.
- A page whose handler runs over the limit ends; its `lv` is canceled and its browser joins again.
- A connection ends after 60 seconds without a message from the browser; the page connects again.
- A busy page handles every click and message later; it dropped them once 64 were waiting.

### Removed

- **Breaking:** `bennu.ServerEvent`, `bennu.Warnings` and `bennu.Down`, with the `HandleServerEvent` method of a view's state.

### Fixed

- A call returns the result of a handler that ran just before its actor ended; it sometimes returned `bennu.ErrNoProcess`.

[Unreleased]: https://github.com/bilus/bennu/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/bilus/bennu/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/bilus/bennu/compare/v0.0.4...v0.1.0
