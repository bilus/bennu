# Tutorial: editorial notes

Kept away from the writing agent, which writes as if every feature exists.

## Mark in red after the agent finishes

New design, beyond the five stages in `todo.org`:

1. `live.WithPageTitle` and `live.WithStylesheets` (chapters 4 and 12).
2. `phx-dblclick` (chapter 11). The Phoenix client has no double-click
   binding, so livetempl's client script adds one.
3. An `autofocus` input that gets focus when the server adds it (chapter 11).
4. livegen writing the `<name>Component` function (chapter 1 on). Hand-written
   today.
5. Form identity: every binding on a `<form>` gets `lv.WithID` with the name of
   the field in `for` (chapters 5, 10 and 11).
6. Row identity: a binding on the loop variable, or a field of it, gets
   `lv.WithID` with the row's root `id`, and livegen writes `DispatchTarget` for
   the loop (chapters 10 and 11).
7. Dispatch looks the rest of an event name up in the row's table (chapter 11).
   Today's walk calls `DispatchTarget` for every id segment, so
   `todo-3/Edit/todo:Save` fails at `Edit`.
8. A nested instance named after its field, `@counterPage(lv, &s.Left)` with no
   `WithID` (chapter 13). Today two instances of one type are a generation
   error until the author writes `lv.WithID`.

The `>` blocks labelled NEW CODE in red were added by hand after the agent
finished: chapters 1, 4, 5, 6, 10, 11 and 12.

## Planned, not implemented, not red

- The syntax sugar (stage 4).
- `if`, `for` and keyed rows (stage 3).
- `validate` tags and the "is required" message (stage 2).
- The inserted `phx-change` and `id` (stage 1).
