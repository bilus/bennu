# Prompt: the livetempl tutorial

You are writing a tutorial for livetempl, a Go library for live web pages. The
reader is a Go developer who has used `net/http` and has seen HTML templates.
The reader has not used templ, livetempl or Phoenix LiveView.

Everything you need is in this prompt. Do not read, search or run anything in
the repository, and do not try to compile the code. You may run `wc`, `grep` and
your prose checks on the files you write.

## Deliverables

Write these files, and nothing else:

| File | Chapter |
|---|---|
| `docs/tutorial/README.md` | the index |
| `docs/tutorial/01-first-page.md` | Install and serve a page |
| `docs/tutorial/02-events.md` | Handle a click |
| `docs/tutorial/03-event-values.md` | Send a value with an event |
| `docs/tutorial/04-todomvc-page.md` | Start TodoMVC |
| `docs/tutorial/05-adding-todos.md` | Add todos with a form |
| `docs/tutorial/06-the-list.md` | Show the list |
| `docs/tutorial/07-validation.md` | Validate the title |
| `docs/tutorial/08-toggle-and-delete.md` | Complete and delete todos |
| `docs/tutorial/09-filters.md` | Filters and bulk actions |
| `docs/tutorial/10-row-state.md` | Give each row its own state |
| `docs/tutorial/11-inline-editing.md` | Edit a todo in place |
| `docs/tutorial/12-loading-and-saving.md` | Keep todos across reloads |
| `docs/tutorial/13-next-steps.md` | Where to go next |

The chapter titles above are working titles. Choose your own.

Length: 300 to 1100 words per chapter, counting everything outside fenced code
blocks. Text inside `>` blocks counts. The index stays under 200 words: one
paragraph on what the reader builds, then the list of chapters with links.

## Process

Invoke the `prose-contract` skill before you write anything, and follow it for
every chapter. For this assignment:

- Main actors: you (the reader), the browser and the server. The objects whose
  actions drive the tutorial: livegen, the page state and the form.
- Topic: teaching a Go developer to build TodoMVC with livetempl.
- The contract's process (outline, review, draft, checks, review rounds) runs
  once per chapter. A chapter's outline claims are its sections.
- The named source for every technical claim is this prompt's reference.
  Verifying a claim means checking it against the reference.
- If you cannot spawn reviewer sub-agents, run each review pass yourself as a
  separate step, with only the material the contract gives the reviewer.
- Exemptions from the contract:
  - The tutorial addresses the reader as "you" throughout. The limit of two
    direct addresses does not apply.
  - Numbers in code, commands, URLs and ports, and counts that the running
    application shows, are native to the narrative.
  - Claims about livetempl's behavior are sourced by the reference in this
    prompt. State the behavior; do not cite a source.
  - A chapter may open with one sentence naming what the reader builds in it.
    A chapter ends with a "Review" list of what it introduced, three to five
    items, and one sentence naming the next chapter's goal. Rules B9 and B18 do
    not apply to those parts.

Word choice and voice are yours, within the contract.

## Voice and structure

The model is the Huma tutorial (huma.rocks/tutorial). You do not need to fetch
it. Its pages follow one pattern:

- One sentence states the goal of the page.
- Short sections, each named after a task, each with 50 to 150 words of prose
  around one code block.
- Second person and imperative mood, present tense.
- Whole files in code blocks, commands in `bash` blocks, and the result of a
  command after it.
- A "Review" list at the end, then a pointer to the next page.

Rules for this tutorial:

1. One concept at a time. A chapter introduces the elements its outline entry
   lists, and nothing else, at the point where the application needs them.
2. TodoMVC is the trunk. From chapter 4 on, every section adds to the
   application or explains what was just added, and every chapter ends with the
   application running. Chapters 1 to 3 build a counter, which teaches the page,
   the event and the event value before TodoMVC starts.
3. Every internal goes in a `>` block: the desugared template, generated code,
   event names, dispatch, frames on the socket, diffs. The trunk text never
   mentions them. A reader who skips every `>` block still finishes the
   application. Prefix every line of a `>` block with `> `, including the lines
   of a fenced code block inside it. Each `>` block opens with a short bold
   label, such as `> **Under the hood**`. Keep the label the same across the
   tutorial.
4. The reader writes the syntax in this prompt's "Syntax" section. The
   desugared form of a template appears only in `>` blocks.
5. No record of decisions made while writing, no remarks about the tutorial
   itself, no notes to the reviewer. Talk to the reader about their
   application.
6. Name the file above each code block. Show a whole file when it is short.
   For a longer file, show the changed part with enough surrounding lines to
   place it, and say which function or element it replaces.
7. Every chapter ends with the command that runs the application and what the
   reader sees in the browser.
8. Chapter title as `#`, sections as `##`, sentence case.
9. No comparisons with other frameworks. One exception: the first `>` block in
   chapter 1 may say that the browser runs Phoenix LiveView's JavaScript client.
10. Describe only what this prompt describes. Do not add features, options or
    functions, and do not describe behavior the reference does not state.

The code in the "Reference code" section is where the chapters arrive. Chapter
3 ends with the counter as given. Chapter 12 ends with TodoMVC as given. You
decide how the code grows between those points, within each chapter's outline.

## Outline

### Part 1: the counter

**1. Install and serve a page.** Builds a page that shows "Count: 0".
Introduces: the module setup and the livegen tool, the page state struct, the
mount function, a template whose first parameter is `lv live.Ctx`,
`live.NewApp`, `app.Handler`, `app.Assets`, `app.Socket`, and running livegen.
Under the hood: the two generated files, the tree function with its statics and
slots, the component function, what happens on the first request and on the
socket join, the join's payload.

**2. Handle a click.** Builds the + and - buttons. Introduces: a handler
method, the call binding `phx-click={ c.Inc(lv) }`, and the render after each
event. Reinforces: the state and the mount. Under the hood: `live.On`, the event
name `counter:Inc`, the generated dispatch table, the event frame and the diff
that answers it.

**3. Send a value with an event.** Builds the Reset and 100 buttons.
Introduces: a handler parameter after `lv`, a call binding with an argument,
and livegen's check of the argument against the parameter's type. Reinforces:
handlers and diffs. Under the hood: `phx-value-n`, `live.Param` in the entry,
the value in the frame.

### Part 2: TodoMVC

**4. Start TodoMVC.** Builds a new project with the styled TodoMVC header, an
input that does nothing yet, and a footer that shows only when there are todos.
Introduces: `live.WithPageTitle`, `live.WithStylesheets`, `if` in a template,
and methods on the state for derived text. Reinforces: the setup from chapter 1.
Under the hood: how `if` splits the template, and what the diff carries when the
branch changes.

**5. Add todos with a form.** Builds the new-todo form. A submit appends a
todo, the input clears, and the footer count appears. Introduces: a form struct
that embeds `form.Form`, the `form:"title"` tag, `for={ s.New }`,
`value={ s.New.Title }`, `phx-submit={ s.Add(lv) }`, and clearing the form by
assigning an empty struct. Reinforces: handler methods. Under the hood: the
desugared form, the event name `New/todos:Add`, the entry's steps (decode,
validate, then the handler inside `form.Update`), the form frame, and the text
the form keeps for each input. The chapter ends with the form accepting an
empty title.

**6. Show the list.** Builds the list of todos. Introduces: `for` in a
template, the `id` on each row's root element as the row's key, and the slice
of pointers. Reinforces: `if` from chapter 4, and the Add handler from chapter
5, which now shows its result. Under the hood: rows keyed by their `id`, statics
shared by every row, and the diff after an append, described in prose without
JSON.

**7. Validate the title.** Builds the validation error under the input, and a
rule for a title made of spaces. Introduces: `validate:"required"`,
`Error("title")`, `phx-change={ s.New.Changed(lv) }` with an empty `Changed`
method, `HasErrors()` in the Add handler, and a `Validate()` method with
`AddError`. Reinforces: the form from chapter 5 after a chapter away from it,
and the entry's steps. Under the hood: the rules run on every change and submit
event, before the handler; a change validates the inputs the user has touched,
a submit validates every input; an error a handler adds stays.

**8. Complete and delete todos.** Builds the checkbox and the delete button on
each row, and the completed style. Introduces: a value from the row in a call
binding, `s.Toggle(lv, t.ID)` and `s.Destroy(lv, t.ID)`, `checked?={ t.Done }`,
and `class={ rowClass(t) }`. Reinforces: parameters from chapter 3, now with a
value per row, and the keys from chapter 6. Under the hood: `phx-value-id`, the
generated `live.Arg[string]`, the value in the frame, and the diff when one
row's class changes.

**9. Filters and bulk actions.** Builds the All, Active and Completed filters,
the items-left count, toggle-all and clear-completed. Introduces: `Visible()`
as the loop's range, a literal argument that names a filter, and derived state
in methods rather than fields. Reinforces: parameters from chapters 3 and 8,
`if` from chapter 4, and handler methods from chapter 2. Under the hood: a class
attribute with an expression is one slot, and a filter change removes and adds
rows by key.

**10. Give each row its own state.** Builds the same application, with Toggle
as a method of the row, `t.Toggle(lv)`, and Destroy staying on the page.
Introduces: methods on a row, the row's `id` as its identity for events, and
the rule: a row's method changes the row, and a change to the list belongs to
the page. Reinforces: the form's identity from chapter 5, which is the same
mechanism. Under the hood: the `lv.WithID("todo-" + t.ID)` that livegen adds,
the event name `todo-3/todo:Toggle`, the generated `DispatchTarget` and the
row's dispatch table, the way the server follows the name to the row, and why
the slice holds pointers.

**11. Edit a todo in place.** Builds double-click to edit, Enter or blur to
save, and Escape to cancel. Introduces: an edit form on each row, `form.New`,
`phx-dblclick`, `autofocus` on an input the server adds, `phx-blur`, and
`phx-keydown` with `phx-key="Escape"`. Reinforces: forms and validation from
chapters 5 and 7, and row identity from chapter 10. Under the hood: the edit
form's event names, `todo-3/Edit/todo:Save` and `todo-3/todo:Save`; a blur
carries no form data, and the change events keep `t.Edit` current; two forms of
one type with separate state; why Save checks `Editing`.

**12. Keep todos across reloads.** Builds a store that every tab shares. The
mount loads from it, and the handlers write to it. Introduces: a mount
written as a closure in `main`, which uses the store created there, and rows
that hold the store.
Reinforces: the mount from chapter 1, and row methods from chapter 10. Under the
hood: the mount runs for the page request and again for the socket, and
`lv.Connected()` tells the two apart; what a reconnect does, and how each form
gets its typed text back.

**13. Where to go next.** Short. Names the features this tutorial did not use,
from the "Beyond the tutorial" part of the reference, with one sentence each.

## Library reference

This section states how livetempl works, as the tutorial presents it. The
snippets under "Generated code" and "On the socket" are simplified for reading:
use them in `>` blocks as given, with names adapted to the chapter.

### Install and tools

- The module is `github.com/bilus/live-templ`. The tutorial uses two packages:
  `live` for the app, pages and events, and `form` for forms.
- Templates are templ files (`.templ`). templ is a Go templating language: a
  `templ` declaration looks like a Go function whose body is HTML, and
  `{ expr }` puts a Go expression into the HTML. `if` and `for` work as in Go.
  `attr?={ cond }` writes a boolean attribute when `cond` is true.
- livegen is the one generator. It reads each `.templ` file and writes two Go
  files next to it: `x_templ.go`, the HTML renderer, and `x_live.go`, the live
  parts. Do not edit either. Run livegen again after changing a template.
- A new project:

  ```bash
  mkdir counter && cd counter
  go mod init example.com/counter
  go get github.com/bilus/live-templ
  go get -tool github.com/bilus/live-templ/cmd/livegen
  ```

- Generate, then run:

  ```bash
  go tool livegen
  go mod tidy
  go run .
  ```

  `go tool livegen` walks the current directory. `go mod tidy` is needed once,
  after the first generation.

### A page

A page has three parts:

- A state struct. Each browser tab that opens the page gets its own value of
  it, which the server keeps for as long as the tab stays connected.
- A mount function, `func(lv live.Ctx) (*S, error)`, which builds the state.
- A template, `templ name(lv live.Ctx, s *S)`, which renders the state. The
  first parameter is always the ctx, named `lv` by convention.

livegen writes a component function for each such template, named after it
with `Component` added: `counterPage` gets `counterPageComponent`. The app
serves the page:

```go
app := live.NewApp()
mux := http.NewServeMux()
mux.Handle(app.Handler("/", counterPageComponent, mountCounter))
mux.Handle(app.Assets())
mux.Handle(app.Socket())
log.Fatal(http.ListenAndServe("localhost:4000", mux))
```

- `app.Handler(path, component, mount)` returns the pattern `GET <path>` and
  the handler for it, so `mux.Handle` takes its result directly.
- `app.Assets()` serves the JavaScript client under `/assets/`.
- `app.Socket()` serves the WebSocket at `/live/websocket`.
- The app writes the HTML document around the page: the head, the two client
  scripts, and the code that connects the socket.

What happens when the browser opens the page:

1. The browser requests the page. The server runs the mount, renders the
   template to HTML, and sends the whole document. The page is readable before
   any JavaScript runs.
2. The client script connects the socket and joins the page. The server runs
   the mount again, for this connection, and sends the page's tree.
3. From then on, the browser sends events over the socket, and the server
   answers each with a diff.

`lv.Connected()` is false during the first mount and true during the second.
A reload starts both again with a fresh state.

### Generated code

The tree function renders the template as statics and slots. The statics are
the parts of the markup that never change. A slot holds the value of one
expression.

```go
func counterPageTree(lv live.Ctx, c *counter) (*tree.Tree, error) {
	t_g1 := tree.New([]string{"<h1>Count: ", "</h1>"})
	t_g1.Set(0, tree.Text(c.Count))
	return t_g1, nil
}
```

The component function joins the HTML renderer and the tree function:

```go
func counterPageComponent(lv live.Ctx, c *counter) live.Component {
	return live.MustComponent(live.NewComponent(
		counterPage(lv, c).Render,
		func(context.Context) (*tree.Tree, error) { return counterPageTree(lv, c) },
	))
}
```

The dispatch table maps event names to the code that runs the handler. livegen
writes one per state type that has handlers:

```go
func (c *counter) DispatchTable() live.DispatchTable {
	return live.DispatchTable{
		"counter:Dec": func(lv live.Ctx, _ live.Event) error {
			c.Dec(lv)
			return nil
		},
		"counter:Inc": func(lv live.Ctx, _ live.Event) error {
			c.Inc(lv)
			return nil
		},
	}
}
```

A handler with a parameter reads it from the event:

```go
"counter:Set": func(lv live.Ctx, e_g1 live.Event) error {
	n_g1, err_g1 := live.Param[int](e_g1, "n")
	if err_g1 != nil {
		return err_g1
	}
	c.Set(lv, n_g1)
	return nil
},
```

### On the socket

Frames are JSON arrays. The join's reply carries the tree: the statics under
`"s"`, and each slot's value under its index.

```json
{"0":"0","s":["<h1>Count: ","</h1>"]}
```

A click:

```json
["4","12","lv:phx-F1a2","event",{"type":"click","event":"counter:Inc","value":{}}]
```

The reply carries the diff: only the slots whose values changed.

```json
["4","12","lv:phx-F1a2","phx_reply",{"status":"ok","response":{"diff":{"0":"1"}}}]
```

A click with a value:

```json
["4","13","lv:phx-F1a2","event",{"type":"click","event":"counter:Set","value":{"n":"100"}}]
```

A form submit carries the inputs URL-encoded:

```json
["4","14","lv:phx-F1a2","event",{"type":"form","event":"New/todos:Add","value":"title=Buy+milk"}]
```

For lists, describe the diff in prose. Do not show JSON for a list.

### Syntax

The reader writes these forms. Each desugars as shown, before generation.

| The reader writes | Desugared |
|---|---|
| `phx-click={ c.Inc(lv) }` | `phx-click={ live.On(lv, c.Inc) }` |
| `phx-click={ c.Set(lv, 100) }` | `phx-click={ live.On(lv, c.Set) } phx-value-n="100"` |
| `phx-click={ s.Destroy(lv, t.ID) }` | `phx-click={ live.On(lv, s.Destroy) } phx-value-id={ t.ID }` |
| `<form for={ s.New } phx-submit={ s.Add(lv) }>` | `<form for={ live.For(lv.WithID("New"), s.New) } phx-submit={ live.On(lv.WithID("New"), s.Add) }>` |
| `value={ s.New.Title }` | `value={ s.New.Text("title") }` |
| `phx-click={ t.Toggle(lv) }` in a row | `phx-click={ live.On(lv.WithID("todo-" + t.ID), t.Toggle) }` |

Event bindings:

- Any `phx-` event attribute takes a call of a handler method with `lv` first:
  `phx-click`, `phx-submit`, `phx-change`, `phx-blur`, `phx-keydown`,
  `phx-dblclick`.
- Each further argument binds to the handler's parameter of the same position.
  livegen names the `phx-value-` attribute after the parameter: `Set(lv
  live.Ctx, n int)` gets `phx-value-n`.
- A parameter may be a `string`, `int`, `int64`, `float64` or `bool`.
- livegen checks a literal argument against the parameter's type when it
  generates, and stops with an error that names the element and the handler. For
  `c.Set(lv, "ten")` the error is `<button phx-value-n="ten">: Set wants int`. An argument that is an expression gets the
  same check from the Go compiler, because the tree wraps it:
  `live.Arg[string](t.ID)`.
- `live.On` renders the event name. The name is the receiver's type and the
  method, `counter:Inc`, behind the ctx's ids, if it has any: `todo-3/todo:Toggle`.

Forms:

- `for={ s.New }` on a `<form>` names the form struct that the form's events
  decode into. On a `<label>`, `for` keeps its HTML meaning.
- Every binding on the `<form>` element itself gets the struct field's name as
  an id: `lv.WithID("New")`. The event name becomes `New/todos:Add`. Two forms
  of one type on one page get separate event names this way.
- `value={ s.New.Title }` renders the text the form keeps for that input. The
  form keeps the text as the user typed it, apart from the parsed field, so a
  text that fails to parse stays in the input.
- A `<form>` without `phx-change` gets one that records the inputs without
  running the rules. A `<form>` without an `id` gets one. The client needs
  both to restore a form after a reconnect.

Rows:

- In a `for` loop, give the root element of each row an `id`, such as
  `id={ "todo-" + t.ID }`. livegen uses it as the row's key.
- A binding whose receiver is the loop variable, or a field of it, gets the
  row's `id` as an id: `lv.WithID("todo-" + t.ID)`. A binding on the page state
  inside the loop does not.

### Handlers

- A handler is a method whose first parameter is `lv live.Ctx`. It has no
  return value.
- After each event the server runs the handler, renders the page again, and
  sends the diff.
- A handler that changes the list belongs to the page state. A handler that
  changes one row belongs to the row.

### Forms

A form struct embeds `form.Form` and tags one field per input:

```go
type todoForm struct {
	form.Form

	Title string `form:"title" validate:"required"`
}
```

- `form:"title"` names the input: `<input name="title">`.
- `validate:"..."` takes the rules of go-playground/validator. The rule
  `required` gives the validation error "is required".
- Methods from `form.Form`:
  - `Text(name) string`: the input's text.
  - `Error(name) string`: the input's validation error, empty when it has none.
    An input shows its first error.
  - `HasErrors() bool`: whether any input has a validation error.
  - `AddError(name, msg string)`: records a validation error.
- A form struct may have a `Validate()` method for rules the tags cannot
  express. It runs after the tag rules, and calls `AddError`.
- `form.New(v)` returns `v` with the text of each input filled from its field.
  Use it to start a form with values. A zero struct renders empty inputs.
- Assigning a new struct, `s.New = todoForm{}`, clears the inputs and the
  errors.

The generated entry for a form event runs these steps:

```go
"New/todos:Add": func(lv live.Ctx, e_g1 live.Event) error {
	if err_g1 := form.Decode(&s.New, e_g1); err_g1 != nil {
		return err_g1
	}
	if err_g2 := form.Validate(&s.New); err_g2 != nil {
		return err_g2
	}
	return form.Update(&s.New, func() {
		s.Add(lv.WithID("New"))
	})
},
```

1. `form.Decode` reads the inputs into the struct, and records the text of
   each.
2. `form.Validate` runs the tag rules, then the struct's `Validate()`.
3. `form.Update` runs the handler. When the handler changes a field, Update
   writes that field's text, so the input shows the new value. An error the
   handler adds stays.

When the rules run:

- On every change event and every submit event, before the handler.
- A change event validates only the inputs the user has touched, so an
  untouched input shows no error. A submit validates every input.
- The handler runs on a submit even when the form has errors, so the handler
  checks `HasErrors()` first.
- An empty `Changed` method is enough for validation as the user types:
  `phx-change={ s.New.Changed(lv) }`. The rules run before it.

### Rows with their own state

When a row's handler is a method of the row, livegen writes a `DispatchTarget`
on the page state for the loop, and a dispatch table for the row's type:

```go
func (s *todos) DispatchTarget(id string) (any, bool) {
	for _, t := range s.Visible() {
		if "todo-"+t.ID == id {
			return t, true
		}
	}
	return nil, false
}

func (t *todo) DispatchTable() live.DispatchTable {
	return live.DispatchTable{
		"todo:Toggle": func(lv live.Ctx, _ live.Event) error {
			t.Toggle(lv)
			return nil
		},
	}
}
```

The server follows an event name to its handler. It looks the whole name up in
the page's table first. When the name starts with an id, the server asks the
page's `DispatchTarget` for that row, and looks the rest of the name up in the
row's table. For `todo-3/todo:Toggle`, the rest is `todo:Toggle`. For
`todo-3/Edit/todo:Save`, the rest is `Edit/todo:Save`, which the row's table
holds as the entry that decodes into the row's `Edit` form.

`DispatchTarget` returns the row itself, so the rows are pointers:
`Items []*todo`. A handler on a copy would change the copy.

### Client bindings

- `phx-click`: a click.
- `phx-dblclick`: a double-click.
- `phx-submit` on a form: the form's submit, with every input.
- `phx-change` on a form: any input's change, with every input.
- `phx-blur` on an input: the input loses focus. The event carries no form
  data.
- `phx-keydown` on an input: a key press. With `phx-key="Escape"`, only the
  Escape key sends the event.
- `autofocus` on an input: the input gets focus when the page loads, and also
  when the server adds it to a page that is already open.

### App options

```go
app := live.NewApp(
	live.WithPageTitle("todos"),
	live.WithStylesheets(
		"https://cdn.jsdelivr.net/npm/todomvc-common@1/base.css",
		"https://cdn.jsdelivr.net/npm/todomvc-app-css@2/index.css",
	),
)
```

- `live.WithPageTitle` sets the document's title.
- `live.WithStylesheets` adds a stylesheet link to the document's head for each
  URL.

### Reconnects

When the socket drops and reconnects, for example after a server restart, the
client joins again and the server runs the mount again. The client then sends
each form's current inputs as a change event, so every form gets back the text
the user typed. livegen gives every form an `id` and a `phx-change` for this.

### Beyond the tutorial

For chapter 13 only:

- A template can call another template for a nested part of the page with its
  own state: `@counterPage(lv, &s.Left)`. The instance takes its identity from
  its field, `Left`, as a form does.
- A route with a pattern, `app.Handler("/lists/{list}", ...)`, gives the mount
  the value through `lv.PathValue("list")`.
- `live.WithSession(read)`, passed to `app.Handler` after the mount, reads a
  session from the request, such as a cookie. The mount and the handlers read
  it with `lv.Session("user")`.

## Reference code

### The counter, at the end of chapter 3

`main.go`:

```go
package main

import (
	"log"
	"net/http"

	"github.com/bilus/live-templ/live"
)

func main() {
	app := live.NewApp()
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/", counterPageComponent, mountCounter))
	mux.Handle(app.Assets())
	mux.Handle(app.Socket())
	log.Println("listening on http://localhost:4000")
	log.Fatal(http.ListenAndServe("localhost:4000", mux))
}
```

`counter.go`:

```go
package main

import "github.com/bilus/live-templ/live"

// counter is the page state.
type counter struct {
	Count int
}

// mountCounter starts each tab at zero.
func mountCounter(lv live.Ctx) (*counter, error) {
	return &counter{}, nil
}

func (c *counter) Inc(lv live.Ctx) { c.Count++ }

func (c *counter) Dec(lv live.Ctx) { c.Count-- }

// Set replaces the count.
func (c *counter) Set(lv live.Ctx, n int) { c.Count = n }
```

`counter.templ`:

```templ
package main

import "github.com/bilus/live-templ/live"

templ counterPage(lv live.Ctx, c *counter) {
	<h1>Count: { c.Count }</h1>
	<button phx-click={ c.Dec(lv) }>-</button>
	<button phx-click={ c.Inc(lv) }>+</button>
	<button phx-click={ c.Set(lv, 0) }>Reset</button>
	<button phx-click={ c.Set(lv, 100) }>100</button>
}
```

### TodoMVC, at the end of chapter 12

The project is `example.com/todomvc`, served at `/` on `localhost:4000`.

`main.go`:

```go
package main

import (
	"log"
	"net/http"

	"github.com/bilus/live-templ/live"
)

func main() {
	app := live.NewApp(
		live.WithPageTitle("todos"),
		live.WithStylesheets(
			"https://cdn.jsdelivr.net/npm/todomvc-common@1/base.css",
			"https://cdn.jsdelivr.net/npm/todomvc-app-css@2/index.css",
		),
	)
	st := newStore()
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/", todosPageComponent, func(lv live.Ctx) (*todos, error) {
		s := &todos{store: st, Filter: "all"}
		for _, r := range st.All() {
			s.Items = append(s.Items, newTodo(st, r))
		}
		return s, nil
	}))
	mux.Handle(app.Assets())
	mux.Handle(app.Socket())
	log.Println("listening on http://localhost:4000")
	log.Fatal(http.ListenAndServe("localhost:4000", mux))
}
```

`store.go`:

```go
package main

import (
	"slices"
	"strconv"
	"sync"
)

// record is a todo as the store keeps it.
type record struct {
	ID    string
	Title string
	Done  bool
}

// store keeps the todos for every tab. A real application uses a database.
type store struct {
	mu      sync.Mutex
	records []record
	next    int
}

func newStore() *store { return &store{} }

// All returns a copy of the records, oldest first.
func (st *store) All() []record {
	st.mu.Lock()
	defer st.mu.Unlock()
	return slices.Clone(st.records)
}

// Add stores a todo with the title and returns its record.
func (st *store) Add(title string) record {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.next++
	r := record{ID: strconv.Itoa(st.next), Title: title}
	st.records = append(st.records, r)
	return r
}

// Put replaces the record with the same ID.
func (st *store) Put(r record) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i := range st.records {
		if st.records[i].ID == r.ID {
			st.records[i] = r
		}
	}
}

// Delete removes the records with the IDs.
func (st *store) Delete(ids ...string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.records = slices.DeleteFunc(st.records, func(r record) bool {
		return slices.Contains(ids, r.ID)
	})
}
```

`todos.go`:

```go
package main

import (
	"slices"
	"strings"

	"github.com/bilus/live-templ/form"
	"github.com/bilus/live-templ/live"
)

// todos is the page state: the new-todo form, the rows and the filter.
type todos struct {
	store  *store
	New    todoForm
	Items  []*todo
	Filter string
}

// todo is one row, with its own edit form.
type todo struct {
	store   *store
	ID      string
	Title   string
	Done    bool
	Editing bool
	Edit    todoForm
}

// todoForm is the title's form, for adding a todo and for editing one.
type todoForm struct {
	form.Form

	Title string `form:"title" validate:"required"`
}

func newTodo(st *store, r record) *todo {
	return &todo{store: st, ID: r.ID, Title: r.Title, Done: r.Done}
}

func (t *todo) record() record {
	return record{ID: t.ID, Title: t.Title, Done: t.Done}
}

// Validate rejects a title made of spaces, which the required tag accepts.
func (f *todoForm) Validate() {
	if f.Title != "" && strings.TrimSpace(f.Title) == "" {
		f.AddError("title", "cannot be only spaces")
	}
}

// Changed runs after the rules, on each change to the form.
func (f *todoForm) Changed(lv live.Ctx) {}

// Add stores a new todo and clears the form.
func (s *todos) Add(lv live.Ctx) {
	if s.New.HasErrors() {
		return
	}
	r := s.store.Add(strings.TrimSpace(s.New.Title))
	s.Items = append(s.Items, newTodo(s.store, r))
	s.New = todoForm{}
}

// Destroy removes the todo with the id.
func (s *todos) Destroy(lv live.Ctx, id string) {
	s.Items = slices.DeleteFunc(s.Items, func(t *todo) bool { return t.ID == id })
	s.store.Delete(id)
}

// ToggleAll marks every todo done, or every todo not done when all are.
func (s *todos) ToggleAll(lv live.Ctx) {
	done := !s.AllDone()
	for _, t := range s.Items {
		t.Done = done
		s.store.Put(t.record())
	}
}

// ClearCompleted removes the done todos.
func (s *todos) ClearCompleted(lv live.Ctx) {
	var ids []string
	for _, t := range s.Items {
		if t.Done {
			ids = append(ids, t.ID)
		}
	}
	s.Items = slices.DeleteFunc(s.Items, func(t *todo) bool { return t.Done })
	s.store.Delete(ids...)
}

// SetFilter chooses the rows the list shows: all, active or completed.
func (s *todos) SetFilter(lv live.Ctx, filter string) { s.Filter = filter }

// Toggle flips the row between done and not done.
func (t *todo) Toggle(lv live.Ctx) {
	t.Done = !t.Done
	t.store.Put(t.record())
}

// StartEdit opens the edit form with the current title.
func (t *todo) StartEdit(lv live.Ctx) {
	t.Editing = true
	t.Edit = form.New(todoForm{Title: t.Title})
}

// Save stores the edited title, while the row is editing and the title is valid.
func (t *todo) Save(lv live.Ctx) {
	if !t.Editing || t.Edit.HasErrors() {
		return
	}
	t.Title = strings.TrimSpace(t.Edit.Title)
	t.Editing = false
	t.store.Put(t.record())
}

// Cancel closes the edit form and keeps the title.
func (t *todo) Cancel(lv live.Ctx) { t.Editing = false }

// Visible is the rows the filter shows.
func (s *todos) Visible() []*todo {
	switch s.Filter {
	case "active":
		return slices.DeleteFunc(slices.Clone(s.Items), func(t *todo) bool { return t.Done })
	case "completed":
		return slices.DeleteFunc(slices.Clone(s.Items), func(t *todo) bool { return !t.Done })
	}
	return s.Items
}

// Left is the number of todos not done.
func (s *todos) Left() int {
	n := 0
	for _, t := range s.Items {
		if !t.Done {
			n++
		}
	}
	return n
}

// LeftLabel is the text after the count.
func (s *todos) LeftLabel() string {
	if s.Left() == 1 {
		return "item left"
	}
	return "items left"
}

// AllDone reports whether there are todos and every one is done.
func (s *todos) AllDone() bool { return len(s.Items) > 0 && s.Left() == 0 }

// HasDone reports whether any todo is done.
func (s *todos) HasDone() bool { return s.Left() < len(s.Items) }

// rowClass is the row's class list for the TodoMVC stylesheet.
func rowClass(t *todo) string {
	var classes []string
	if t.Done {
		classes = append(classes, "completed")
	}
	if t.Editing {
		classes = append(classes, "editing")
	}
	return strings.Join(classes, " ")
}

// filterClass marks the link of the current filter.
func filterClass(current, filter string) string {
	if current == filter {
		return "selected"
	}
	return ""
}
```

`todos.templ`:

```templ
package main

import "github.com/bilus/live-templ/live"

templ todosPage(lv live.Ctx, s *todos) {
	<section class="todoapp">
		<header class="header">
			<h1>todos</h1>
			<form id="new-todo" for={ s.New } phx-change={ s.New.Changed(lv) } phx-submit={ s.Add(lv) }>
				<input class="new-todo" name="title" value={ s.New.Title } placeholder="What needs to be done?" autofocus autocomplete="off"/>
				<p class="error">{ s.New.Error("title") }</p>
			</form>
		</header>
		if len(s.Items) > 0 {
			<section class="main">
				<input id="toggle-all" class="toggle-all" type="checkbox" checked?={ s.AllDone() } phx-click={ s.ToggleAll(lv) }/>
				<label for="toggle-all">Mark all as complete</label>
				<ul class="todo-list">
					for _, t := range s.Visible() {
						<li id={ "todo-" + t.ID } class={ rowClass(t) }>
							<div class="view">
								<input class="toggle" type="checkbox" checked?={ t.Done } phx-click={ t.Toggle(lv) }/>
								<label phx-dblclick={ t.StartEdit(lv) }>{ t.Title }</label>
								<button class="destroy" phx-click={ s.Destroy(lv, t.ID) }></button>
							</div>
							if t.Editing {
								<form id={ "edit-" + t.ID } for={ t.Edit } phx-change={ t.Edit.Changed(lv) } phx-submit={ t.Save(lv) }>
									<input class="edit" name="title" value={ t.Edit.Title } autofocus phx-blur={ t.Save(lv) } phx-keydown={ t.Cancel(lv) } phx-key="Escape"/>
									<p class="error">{ t.Edit.Error("title") }</p>
								</form>
							}
						</li>
					}
				</ul>
			</section>
			<footer class="footer">
				<span class="todo-count"><strong>{ s.Left() }</strong> { s.LeftLabel() }</span>
				<ul class="filters">
					<li><a href="#/" class={ filterClass(s.Filter, "all") } phx-click={ s.SetFilter(lv, "all") }>All</a></li>
					<li><a href="#/active" class={ filterClass(s.Filter, "active") } phx-click={ s.SetFilter(lv, "active") }>Active</a></li>
					<li><a href="#/completed" class={ filterClass(s.Filter, "completed") } phx-click={ s.SetFilter(lv, "completed") }>Completed</a></li>
				</ul>
				if s.HasDone() {
					<button class="clear-completed" phx-click={ s.ClearCompleted(lv) }>Clear completed</button>
				}
			</footer>
		}
	</section>
	<footer class="info">
		<p>Double-click to edit a todo</p>
	</footer>
}
```

Before chapter 12, the state has no store: the mount is a plain function,
`mountTodos`, and the page keeps a counter for new ids. Before chapter 10,
Toggle is a page method, `s.Toggle(lv, t.ID)`. Before chapter 11, a row has no
`Editing` or `Edit` fields.

## Before you finish

- Each chapter passes the prose contract's checks, with the exemptions above.
- Each chapter's `>` blocks hold every internal, and the trunk mentions none.
- The code at the end of chapter 3 and chapter 12 matches the reference code.
- Each chapter ends with the application running and a Review list.
- No file mentions this prompt, the contract, the reviewers or your process.
