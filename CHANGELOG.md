# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

- bennu supports Go 1.26. There, `app.Handler` checks the types of its arguments when the program registers the route, and panics on a wrong one.
- A view's state can define `OnParams(lv bennu.Ctx, p bennu.Params) error`. bennu calls it after `OnMount`, to load what the URL's query selects.
- A view's state can define `OnUnmount(lv bennu.Ctx)`, to release what `OnMount` took. It runs once for each state whose `OnMount` succeeded: after the first HTTP render, and when the connected view ends, also after an error or a panic. Its `lv` lasts 5 seconds and can call actors. It does not run if the program exits without `app.Stop()`.

### Changed

To move an application from v0.2.0:

| v0.2.0 | Now |
|---|---|
| actor: `func (c *Counter) Init(lv bennu.Ctx) error` | `func (c *Counter) OnInit(lv bennu.Ctx) error` |
| view: `func (v *view) Init(lv bennu.Ctx) error` | `func (v *view) OnMount(lv bennu.Ctx, p bennu.Params) error` |
| view: `func mount(p bennu.Params) (*view, error)` | `func viewFactory() (*view, error)`; `OnMount` reads `p` |
| `lv.URL`, `lv.PathValue("id")`, `lv.Session("user")` | `p.URL`, `p.PathValue("id")`, `p.Session("user")` in `OnMount` |
| `lv.LookupCrash()` | `p.LookupCrash()` |
| `p.Connected()` | `lv.Connected()` |
| `bennu.NewCtx(ctx, pattern, url, session, connected)` | `bennu.NewCtx(ctx, connected)` |
| `bennu.NewParams(pattern, url, session, connected)` | `bennu.NewParams(pattern, url, session)` |

- **Breaking:** Views get `OnMount(lv bennu.Ctx, p bennu.Params)` that replaces `Init`. An actor, including a view that embeds `bennu.Actor`, has `OnInit` instead of `Init`. Note: if a view is not an actor, its `OnInit` is never called.
- **Breaking:** The factory of a view takes no arguments: `app.Handler(pattern, page, func() (*T, error))`. `OnMount` reads the request from its `bennu.Params`. The same holds for `bennu.WithDevTools`.
- **Breaking:** `bennu.Ctx` has no `URL`, `PathValue`, `Session` and `LookupCrash` any more. `OnMount` reads them from its `bennu.Params`; a handler that needs one reads it from the view's state.
- **Breaking:** `bennu.Params` has no `Connected`; `lv.Connected()` stays.
- **Breaking:** `bennu.NewCtx(ctx, connected)` and `bennu.NewParams(pattern, url, session)` take fewer arguments.
- **Breaking:** The signed session token no longer holds the page's URL, as in Phoenix. The browser can join a view with any URL of its route, such as `/teams/blue` after a request for `/teams/red`, and HTTP middleware does not run for it. `OnMount` must check access to path and query values, for example against `p.Session("user")`, which stays signed.
- A view answers every request with status 500 if its `OnMount`, `OnParams` or `OnUnmount`, or the `OnInit` of a view that embeds `bennu.Actor`, has a wrong signature. The log and devtools name the method.
- `app.Stop()` waits 5 seconds at most for the views, and then 5 seconds at most for the actors. Its error also names each view that still runs.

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
