# Loops in templates: discussion

The plan lives in `todo.org`, entry #347f2 "Loops in templates". This file
tracks the open points, one at a time. When a point settles, its outcome goes
into the plan below and into `todo.org`.

## Points

### 1. `&item` is a copy of the element (settled)

Since Go 1.22 each iteration has its own loop variable, so `&item` points to a
copy, and a handler changes the copy.

Outcome: livegen rejects `&item` when the element is not a pointer. A step
documents the trap in the user guide.

### 2. Rows are never keyed by position (settled)

A click that races a server change lands on whatever row holds the position
now.

- 2.1 How does Phoenix handle keys? Is it a `key` attribute?
- 2.2 Where does the key go when a row has two top-level elements?

Notes:

- HEEx keys a comprehension by index by default. `:key={post.id}` on the
  element with `:for` makes LiveView track rows by that key, which helps
  inserts and reorders. `:key` never reaches the page.
- Phoenix events never depend on a row's position. A handler gets
  `phx-value-*` params and finds the item itself, and a LiveComponent is
  addressed by its explicit `id`. In our plan a component's id in a row comes
  from the row's key, so a position key would route a click to the wrong row.
- A plain EEx `<%= for %>` block can write several roots per row, and Phoenix
  keys it by index, since it takes no `:key`.

Outcome:

- A `key={ expr }` attribute on exactly one top-level element of the loop body
  keys the whole row: everything one iteration writes, so two top-level
  elements move together.
- livegen strips `key` from both renders, and rejects a loop body with no key
  or with two, and a key inside an `if`.
- A body without an element needs a wrapper. Later, a live component call's id
  could serve as the key.
- Keys become required in stage 3.

### 9. DOM identity of a moved row (settled)

- 9.1 Why does the client match rows by DOM `id` and not by the key?

Notes:

- The key never reaches the browser. The client merges `"k"`, `"kc"` and
  `"km"` by position, stitches the whole tree into HTML, and morphs the DOM
  with morphdom. Form state, focus and scroll live in the old DOM nodes, and
  morphdom's node key is `node.id || node.getAttribute("data-phx-id")`.
- `data-phx-id` is a magic id the client invents for every nested rendered
  marked `"r": 1` (one root element). It is stored in the client's rendered
  tree, so it travels with a row entry when a move puts it at a new index, and
  a row moved without changes is sent as a skip marker, so the browser keeps
  the old node whole.
- A row entry of a comprehension is a vector of dynamics, not a rendered, so
  `"r"` cannot go on the row itself. Phoenix renders `<.card :for={...} />` as
  a comprehension whose statics are `["", ""]` and whose one dynamic per row is
  the component's rendered with `"r": 1`.

Outcome: in stage 3, a row whose body has one root element renders as a
nested tree with `"r": 1` inside the row, so a moved row keeps its DOM node,
its inputs and its focus with no user-written `id`. A row with several
top-level elements needs ids on the elements whose state matters, and the
user-facing documentation says so.

- 9.2 Could a transform write `data-phx-id` from the key on every top-level
  element, for multi-root rows too?

Notes: technically yes, but `data-phx-id` is a client internal (`PHX_MAGIC_ID`),
its values and readers can change with any client release, our values would
have to avoid the client's own, and the attribute would show up in the user's
HTML. A plain `id` does the same job through documented behavior, and it is
what Phoenix requires of stream rows. Decided: no transform; the user writes
the ids for multi-root rows, and a documentation step says why.

### 3. Ranging over a map (settled)

Go's map order changes from run to run.

- 3.1 With a key, is that still a problem in practice?
- 3.2 Could the transform insert `slices.Sorted(maps.Keys(m))` and livegen
  warn?

Notes:

- Keys make the diff correct, not the order: every render walks the map in a
  new order, so every diff moves rows, the list jumps on the join, and
  `TestRenderMatchesTempl` fails at random.
- Against the automatic rewrite: it compiles only for `cmp.Ordered` keys, the
  header changes shape (`v := m[k]` inserted), the template file lacks the
  `slices` and `maps` imports, livegen has no channel for a warning, the order
  may not be the one wanted, the sort runs on every render, and `range` stops
  meaning what it means in Go.
- Proposal: reject a range over a map field when the type is visible, with
  `range slices.Sorted(maps.Keys(b.M))` in the message; document the rest.
- With a key from the item, routing still works: `DispatchTarget` finds the
  item by key wherever it comes out, and a page handler gets `phx-value-id`.
  What remains is the visible reshuffle on connect and after every event, and
  `TestRenderMatchesTempl` cannot hold a map test case.

Outcome: livegen rejects a range over a bare map where it can see the type,
with `range slices.Sorted(maps.Keys(b.M))` in the message. A map behind a
method's result stays invisible to livegen, and the documentation step of
stage 4 covers it.

### 4. Dispatch runs the loop again at event time (settled)

- 4.1 Is this how Phoenix works?
- 4.2 Why is it a problem if the loop no longer finds the id?

Notes:

- Phoenix never evaluates the parent's collection again. A LiveComponent keeps
  its own state in the LiveView's process, under a cid assigned at render. An
  event with `phx-target` goes to that component's `handle_event` with the
  stored state. A plain event goes to the LiveView's `handle_event` with the
  `phx-value-*` params.
- Phoenix answers an event for a component that is gone with a no-op:
  `component_handle` gets `:error` from `Diff.write_component` and calls
  `push_noop`. live-templ2 crashes on an unknown target today.
- A HEEx template never queries the database: `mount` or a handler loads the
  rows into an assign, the template ranges over the assign, and change
  tracking skips an untouched assign on re-render. The view syncs with the
  database when code reloads the assign: after a write, on a "Refresh" click,
  or on a PubSub message. Our idiom is the same: load into a state field, range
  over the field. A range over a querying method runs the query on every
  render and again on every event.

Outcome: an event whose id matches no row is a no-op, logged at debug level,
and the session lives on. The documentation step of stage 4 covers loading
rows into a state field.

### 5. Guards in the loop body (settled)

A guard such as `{{ if it.Hidden { continue } }}` skips an element before the
row's markup.

- 5.1 Elaborate.
- 5.2 Instead of repeating the guards in the replay, skip a nil element and
  recover from a panicking key?

Notes:

- The replay in `DispatchTarget` walks the collection and compares keys. With
  the guards left out, it visits the elements the render skipped: a key that
  panics for such an element (`it.Owner().ID` with no owner) would crash the
  replay, a hidden element can still match, and guarded expensive work runs.
- Repeating the guards would keep the replay exact, but the replay has to
  reproduce the control flow before the keyed element, which grows with the
  language (code blocks, then `if` guards, then blocks declaring variables the
  key uses), and a replayed guard could use only the state and the loop
  variables, since `DispatchTarget` has nothing else.
- The flat replay: walk every element, evaluate the key inside a `recover`, and
  treat a panicking key as no match. Guards can use anything, `lv` included,
  and `break` or `continue` before a row's first markup can be allowed in
  stage 1.

Outcome: the flat replay. Its rules:

- Keys are unique across the whole collection, not only among rendered rows,
  or a hidden element could share a key with a visible one and the replay
  might return the hidden twin. The docs require it.
- A key that panics in the replay is a recovered no-match, logged at debug
  level. The state expression of the matched element stays outside the
  `recover`, so a panic there still crashes.
- A hidden-since-render item can still receive a stale click, a late click
  rather than a wrong one.
- Where livegen can see a pointer element type, the replay skips a nil element
  before the key, to spare the cost of a panic.
- The recovery is a runtime helper with a code block of its own in the book,
  and the book explains why a panicking key is a no-match and what it costs.

### 6. Keys must be valid id segments (settled)

`component.NewID` rejects a slash, a colon and an empty segment.

- 6.1 Keys would be set by the user from the item's ID field. Does that make
  sense?

Notes: yes, `key={ item.ID }` is the expected shape. A string id such as
`user:42` would fail at render on the first request.

Outcome: escape keys, in `component`, since that is where the separators live.
`component.KeySegment(v any) string` formats the key with `fmt.Sprint` and
percent-encodes `/`, `:` and `%`. `NewID` keeps its rule, `ParseID` needs no
change, and nothing decodes: the render builds the id from `KeySegment(it.ID)`
and the replay compares `KeySegment(it.ID)` with the event's segment. An empty
key stays a render error, since a zero-value id is a data bug.

Amended in stage 4: `KeySegment` escapes `[` and `]` too, since a row id of a
nested loop holds one bracketed key per loop, `Rows[2][5]`, and
`component.RowKeys` reads them back by the brackets. The sugar transform
writes the id into the template, `lv.WithID(live.RowID("Items", _key6_5))`,
so the dead render and the tree agree on the event name, and the rows of a
second loop over the same collection in one template get the name `Items~2`.
A row that
is gone makes `DispatchTarget` return `nil, true`, which the walk takes as the
no-op of point 4.

### 7. A loop variable that shadows the state parameter (settled)

- 7.1 Show an example `DispatchTarget` that handles loops.

Notes:

- The row's call is named after the collection and the key, so a button in a
  row renders `Items[3]/cell:Inc`, and the walk hands `DispatchTarget` the
  segment `Items[3]`. The generated case copies the loop header as written and
  compares keys through `component.MatchKey`:

```go
case strings.HasPrefix(id, "Items[") && strings.HasSuffix(id, "]"):
	key := id[len("Items[") : len(id)-1]
	for _, it := range b.Items {
		if it == nil {
			continue // the type is visible: a pointer element
		}
		if component.MatchKey(key, func() any { return it.ID }) {
			return it, true
		}
	}
```

- `MatchKey(segment string, key func() any) bool` evaluates the key under a
  `recover`, compares `KeySegment(key())` with the segment, and logs a
  recovered panic at debug level. A nested loop gives one segment,
  `Grid[2][5]`, and a case that walks both loops.
- `for _, b := range b.Items` compiles, with the range expression meaning the
  outer `b`, and the render and the replay copy the header alike, so the
  replay is consistent. livegen's analysis is not: it takes every `b` in the
  body for the page state, looks handler methods up on the wrong type and
  misjudges the "starts at the state" rule.

Outcome: livegen rejects a loop variable named like the state parameter or
`lv`, in stage 1.

### 8. `break` and `continue` after part of a row (settled)

templ writes a row's markup as it goes, and the tree adds a row whole.

- 8.1 Explain why a guard after markup is a problem.

Notes: for `<li>{ it.Title }{{ if it.Draft { continue } }}<em>...</em></li>`,
templ has already written `<li>Title` when the `continue` runs, so the page
shows a broken, unclosed row, while the tree function drops the whole row.
The two renders disagree, and making the tree imitate templ would mean adding
half-built rows. Before the row's first markup, both renders skip the row
alike.

Outcome: `break` and `continue` are allowed before a row's first markup and
rejected after it, with the position in the message (stage 1). TEMPL.org gets
an entry in "Differences from templ" saying so, with the broken-row example.

## Plan

Each stage ships on its own. Every iteration builds a row tree from the loop
body's statics and slots, and only the container of the rows changes from
stage to stage. Steps marked with a point number wait for that point.

### Stage 0. Specs up front (done 2026-09-27)

35 Playwright specs, in `e2e/tests/list.spec.js`, `keyed.spec.js`,
`rows.spec.js` and `grid.spec.js`, each marked `test.fixme(true, 'waits for
stage N')` until its stage lands. The fixture pages `/list`, `/list-empty`,
`/list-dup`, `/rows` and `/grid` and their DOM contract are described in the
book's section "Loops", so a stage builds the page the specs expect.
`markNode` and `isMarked` in `utils.js` tell whether a patch kept a DOM node.

- `list.spec.js`, stage 1 unless noted: the dead render's order; the join
  changes nothing; an append; an insert at the front; a remove; clear and
  refill; a change to one row keeps the other rows' nodes (stage 2); an empty
  list fills; a code block per row; a remove button with the item's id through
  `phx-value`, after a reverse; a handler value from a code block.
- `keyed.spec.js`, stage 3: a reverse keeps each row's node; typed text stays
  with its item through a churn from the input's `phx-keyup`; focus stays
  through the churn; a move with a change keeps the nodes; removing the
  focused row leaves the page working; `dt`/`dd` rows move together; an input
  with an id in such a row keeps text and focus; keys with `/`, `:` and `%`
  survive a reorder; a duplicate key answers 500.
- `rows.spec.js`, stage 4 unless noted: each row's counter counts its own
  clicks; a click after a reverse reaches the same item; a stale event is a
  no-op; a guard hides rows and the rest route; a panicking key behind a guard;
  two loops over one collection; a loop inside a nested component; a computed
  collection; a plain call beside a component; a `break` before the markup
  (stage 1).
- `grid.spec.js`: a nested loop renders a grid, and adding a row and a column
  (stage 1); a change to one cell keeps the other nodes (stage 2); reversing
  the rows moves the inner lists intact (stage 3); a click reaches a cell
  before and after a reorder (stage 4).

Since the client keeps typed text only in the focused input, and morphdom
resets any other input to the server's value, the text-survival specs trigger
the change from the input's own `phx-keyup`.

Not e2e, since they are livegen rejections or wire details: a map range, a
loop without a key or with two, a key inside an `if`, `&item` on a value
element, shadowing, `continue` after markup, a key on a body without an
element, and the `"p"` row templates. Those go into `TestGenerateRejects` and the wire
tests.

### Stage 1. `for` renders naively (done 2026-09-27)

1. The markup parser reads a `for` node: the header copied as written, the
   body parsed by a markup parser of its own into statics, slots and code
   blocks.
2. The tree rendering function builds a row tree per element, writes the rows'
   HTML into a buffer, and sets the loop's slot to that markup.
3. A nested loop and a code block in the body work per row, and so does a page
   handler with a loop variable's value, through `phx-value`.
4. livegen rejects, for now, a component call in a loop body. `break` and
   `continue` are allowed before a row's first markup and rejected after it
   (point 8). It rejects a range over a bare map where it can see the type,
   with `range slices.Sorted(maps.Keys(b.M))` in the message (point 3), and
   a loop variable named like the state parameter or `lv` (point 7).
5. Test cases: `TestGenerate` for the emitted loop, `TestGenerateRejects`, and
   `TestRenderMatchesTempl` for a loop, a nested loop, a code block in a loop
   and a handler with a loop variable.
6. The fixture pages `/list` and `/grid`, and the stage 1 specs of stage 0
   lose their `fixme`.
7. The book gets a section on loops, and TEMPL.org an entry on `break` and
   `continue` after a row's first markup (point 8).

Cost: a change inside the loop resends the loop's whole markup. The wire code
does not change.

Found on the way: templ's parser leaves a whitespace node after a `for`, and
templ's generator writes the body's last trailing space against the node past
it, so the parser looks past whitespace nodes for the next node. Eight render
test cases pin the neighbours of a loop.

### Stage 2. Rows on the wire, by position (done 2026-09-27)

1. `tree.List` holds the row trees, and they share the list's statics.
   `MarshalHTML` writes the rows in order.
2. The join sends `{"s": [...], "k": {"0": {...}, "kc": n}}`, as
   phoenix_live_view 1.2.8 reads it.
3. A diff sends each row's changed slots by position, the appended rows, and a
   smaller `"kc"` for dropped rows. Changed statics resend the whole list.
4. The generator adds each row to the list instead of the buffer.
5. Table-driven test cases for the join payload, the markup and each kind of
   diff. The stage 2 specs lose their `fixme`, and stage 1's stay green.

Found on the way: a section's `CUSTOM_ID` equal to a block's name captures
the noweb reference, so the sections are `tree-rows` and `wire-rows`.

### Stage 3. Keys (done 2026-09-27)

1. The `key` attribute of point 2: read, stripped from both renders, and
   required on every loop. The fixtures of stages 1 and 2 get keys.
2. A row that moved sends its old position, or `[old, diff]` with a change,
   and the list gets `"km": true`. A new key sends its whole row. A duplicate
   key is a render error.
3. A row with one root element renders as a nested tree marked `"r": 1`
   (point 9), so a moved row keeps its DOM node.
4. Test cases: keyed diffs, a missing or doubled `key`. The stage 3 specs
   lose their `fixme`.
5. User-facing documentation: `key` alone keeps a single-root row's inputs and
   focus through a move; a row with several top-level elements needs an `id`
   on each element whose state matters, and why.

Found on the way: stripping the key can leave a loop variable unused in
templ's Go, so livegen puts `_ = key` before the element for templ's render.
And the dead render is templ's and never builds the tree, so the keys
transform (`transform.Keys`) rewrites every loop for both renders: the key
into a variable before the element, and for the dead render alone a set
of keys before the loop and a check before the element, both opening with
`/* dead render only */`, which livegen skips. A duplicate key answers 500.

### Stage 4. Components in loops, routed by key (done 2026-09-27)

1. A component call in a loop body gets its id from the row's key through
   `component.KeySegment`, which escapes the separators (point 6).
2. Its state argument may use the loop's variables when the loop ranges over
   an expression that starts at the state. livegen rejects `&item` when the
   element is not a pointer (point 1).
3. `DispatchTarget` walks the collection and compares keys, with the case
   shape of point 7. The key is evaluated through `component.MatchKey`, a
   runtime helper that recovers from a panic and reports no match
   (point 5). The helper gets its own code block in the book, with the
   reasoning. A nil element is skipped where the type is visible.
4. An event whose id matches no row is a no-op, logged at debug level
   (point 4).
5. Calls in loops get no inlined entries, like ids from expressions.
6. Test cases: `TestComponentIDs` loses the skip of its two loop test cases,
   and gains a nested loop, a guard and a stale id. The fixture page `/rows`,
   and the stage 4 specs lose their `fixme`.
7. User-facing documentation: keys unique across the collection, the `&item`
   trap, map ranges, and loading rows into a state field rather than ranging
   over a query.

### Stage 5. Row templates (done 2026-09-27)

1. Each payload writes every statics array once into a `"p"` table, and `"s"`
   holds its index.
2. Table-driven test cases for a payload with repeated statics. The existing
   specs check the client's side.

### Later. Streams

`live.Stream` and `phx-update="stream"`, as in spike15. Planned on
2026-09-27 as a section of its own in todo.org, in six stages: specs up
front; append-only streams with the operations record on the list, the
`"stream"` wire key and a minimal `live.Stream[T]`; delete and reset;
placement, limits and update-only inserts; components in stream rows; and
the documentation.
