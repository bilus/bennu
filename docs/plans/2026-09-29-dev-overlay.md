# Development mode: warnings and crash reports on the page

## Requirements

1. `lv.Warn(msg, args...)` logs a warning through slog at level Warn, with
   `args` as slog attributes. In a page process, it also records the warning
   with its attributes as text, the component's id and the caller's file and
   line. After each message, a page process whose interpreter has a
   destination for its warnings sends them there, as one Cast after the
   message's own effects; without a destination, it drops them. During the
   dead render, a warning goes to the log alone. A stream insert at a position
   below -1 warns through `lv.Warn` when a render consumes the stream, and
   `At` no longer warns.
2. `live.NewApp(live.WithDevelopment())` turns on development mode. In
   development mode, a join on the topic `live-templ:dev` spawns the
   development process, which answers the join, and every client event on the
   channel, with the ok reply `{"status":"ok","response":{}}`. Without
   development mode, that join gets
   `{"status":"error","response":{"reason":"unmatched topic"}}`, as Phoenix
   answers a topic without a channel, and spawns nothing.
3. In development mode, each page process has the development channel's topic
   as the destination of its warnings. The native engine delivers each Cast to
   the process at its topic as a server event from the sender, after the
   sender's reply to the message. It drops a Cast to a topic without a
   process, and one to a full mailbox with a log line. The development process
   pushes the warnings on `live-templ:dev` as the event `warnings`, with the
   page's topic. A warning from before the overlay's join goes to the log
   alone.
4. A join whose page process crashes gets the join error reply
   `{"status":"error","response":{"reason":"join crashed"}}`, as in Phoenix, in
   every mode. A crash during an event still gets `phx_error`. A Crash effect
   carries the crash report: the phase (join or event), the event's name and
   values, the error's text, the stack frames of a panic, each marked as an
   app frame of the main module or a library frame, and the state printed with
   `%+v`, cut at 8 KB. A returned error has no stack frames.
5. A process ends after a crash. When a process ends, the native engine sends
   each of its monitors that runs a server event from the process with a down
   message, which holds the crash report after a crash; it waits for room in
   the monitor's mailbox. In development mode, each page process has the
   development channel's topic as its monitor, and the development process
   pushes a down message's crash report on `live-templ:dev` as the event
   `crash`, with the page's topic.
6. In development mode, the page's layout loads `/assets/live-templ-dev.js`
   and attaches it to the LiveSocket before `liveSocket.connect()`. The overlay
   joins `live-templ:dev` and shows, on a white background: a yellow badge
   with the warning count; on a click, a panel with the warnings; on a crash, a
   panel with a red header, the error's text, the app frames with the library
   frames folded, the event values, the state and a Refresh link, which
   reloads the page.
7. Without development mode, the page and every frame of a page topic stay as
   they are today, except for requirement 4.

## Questions and assumptions

- The native engine knows nothing of development mode. `Spawn` takes the
  process's interpreter, its join and its monitors, and one loop runs every
  process. The socket picks the interpreter by the join's topic: `engine.Boot`
  boots a page's, and `devchannel.New` returns the development channel's.
  Decided on 2026-09-29.
- The socket's handler becomes the method `App.serveSocket`, which `Socket`
  returns, so the diagram names the function that reads the frames. The
  dead render's handler stays a closure inside `newPageHandler`, since this
  change touches only its layout.
- Monitors are topic names, resolved when the process ends, so the order in
  which processes start does not matter. A down message to a topic without a
  process is dropped.
- The overlay's join comes first. phoenix.js 1.8.9 buffers pushes until the
  socket opens and sends them in order, and after a reconnect it rejoins
  channels in the order they were created. The overlay creates its channel
  before `liveSocket.connect()`. So there is no backlog: a warning from before
  the overlay's join, such as one from a page without the overlay, goes to the
  log alone. Decided on 2026-09-29.
- The development process answers every client event with an ok reply and
  changes nothing. It shows that the channel carries client events; the
  overlay sends none yet. Assumption.
- A server event to a page process: the page interpreter logs it as an
  unknown message and ignores it, as it does today with any unknown message.
  A page's own handling of server events comes with PubSub.
- An app frame is a stack frame of the main module, from
  `debug.ReadBuildInfo`; any other frame is a library frame. In live-templ's
  own tests the main module is live-templ, so the fixtures' frames are app
  frames. Assumption.
- Existing tests that change, and this plan asks for each change:
  - At the gate, the native tests pass the interpreter to `Spawn` and call
    `NewConn` without a boot function. `TestSpawnUnknownPageCreatesNothing`
    and `TestNewConnRejectsANilBoot` go, since native no longer boots
    interpreters. The socket logs a join for an unknown page and answers
    nothing, as native did.
  - Stage 1 drops the log check of `TestAtKeepsAPositionBelowTheEnd`, since
    `Consume` warns instead.
  - Stage 2 changes `TestJoinURLMismatchCrashes` and its doc comment from
    `phx_error` to the "join crashed" reply.
- State cut: 8 KB. Assumption.
- Book prose goes through Codex, from content that I supply and check. The
  plan, the diagrams and the code comments are mine.
- The code lives in the book. The skeleton's blocks carry prose inside
  `{{{missing(...)}}}` until their holes are filled.
- I do not commit. The maintainer commits at the plan gate and at each stage
  boundary, and each review page compares against the last such commit.
- Stage 3 runs the e2e fixture server in development mode, so every spec runs
  with the overlay loaded. Two Apps cannot share one mux, since both register
  `/live/websocket`. The Go tests keep covering the frames without development
  mode. Assumption.

## The change in brief

Every process of a connection runs the same way: the native engine spawns it
with an interpreter, its join and its monitors, and runs its messages in one
loop. The page interpreter and the development interpreter are two
interpreters. With `live.WithDevelopment()`, the page's layout loads the
overlay, which joins the development channel on the page's own socket, and
that join spawns the development process. Each page process gets the
development channel's topic as the destination of its warnings and as its
monitor. `lv.Warn` records a warning, and the page interpreter sends a
message's warnings as a Cast effect, which the native engine delivers to the
development process as a server event. When a page process ends, the native
engine sends its monitors a down message, with the crash report after a
crash. The development interpreter turns warnings and crash reports into
pushes, and the overlay shows the badge, the warnings panel and the crash
panel. A crashed join now gets "join crashed", as in Phoenix.

## Metaphor

An office with internal mail. Each process is a desk with an in-tray, and the
mailroom delivers every note by the desk's name, whatever the desk. The
development process is the safety officer's desk. When a desk empties, the
mailroom tells each desk watching it, with an incident report after an
accident. A full in-tray refuses notes, never notices.

## Stages

### Stage 1: warnings reach the development channel

- Goal: `lv.Warn` logs and records a warning, and in development mode the
  development channel pushes it; the development channel answers its join and
  client events, and without development mode its join gets "unmatched topic".
- Requirement: 1, 2, 3, 7.
- Dependencies: none.
- Holes: `1 interpreter.Ctx.Warn`, `1 stream.At`, `1 stream.Stream.Consume`,
  `1 live.App.serveSocket`, `1 devchannel.Interpreter.Handle`,
  `1 live.translator.VisitPush`.
- Acceptance: `1 TestWarnReachesTheEffects`,
  `1 TestConsumeWarnsBelowMinusOne`, `TestAtKeepsAPositionBelowTheEnd`
  without its log check, `1 TestDevelopmentChannelJoins`,
  `1 TestDevelopmentChannelAnswersAnEvent`,
  `1 TestDevelopmentChannelPushesWarnings`.
- Size: ~150.

### Stage 2: crashes reach the client

- Goal: a crashed join gets "join crashed", a Crash effect carries the full
  crash report, and in development mode the development channel pushes it.
- Requirement: 4, 5.
- Dependencies: 1.
- Holes: `2 interpreter.Interpreter.crash`, `2 live.translator.VisitCrash`,
  `2 native.Conn.run`, `2 native.Conn.down`, `2 live.App.pageMonitors`,
  `2 devchannel.Interpreter.Handle#2`.
- Acceptance: `2 TestJoinCrashRepliesJoinCrashed`,
  `TestJoinURLMismatchCrashes` with its new expectation,
  `2 TestDevelopmentChannelPushesCrash`.
- Size: ~170.

### Stage 3: the overlay

- Goal: in development mode, the page shows the yellow badge, the warnings
  panel and the crash panel with a Refresh link.
- Requirement: 6.
- Dependencies: 1, 2.
- Holes: `3 live.layout`, `3 LiveTemplDev.attach`, and the e2e fixtures: the
  route `/dev/probe` with its probe page, and development mode for the e2e
  server.
- Acceptance: `3 dev-overlay.spec.js`.
- Size: ~300, and the fixtures outside the budget.

Later, outside this plan: the dead render's crash page in development mode,
which also covers #f5935, the source around the failing line, and overlay
events such as Clear and Dismiss.
