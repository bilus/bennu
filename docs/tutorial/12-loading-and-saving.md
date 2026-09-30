# Keep todos across browser reloads

**How will you keep todos across browser reloads?**

Keep todo records outside the page state so reloading a browser tab can load them again.

## Separate records from page state

**Why does reloading discard your changes?**

Change “Buy milk” to “Buy oat milk” and reload the page. Your current application reconstructs the two initial rows, including the original “Buy milk” title. The mount creates a fresh page state; it has no saved record of what you changed. Give the application a store that outlives an individual page instead.

**What does the shared store keep, and how does a mount read it?**

Create `store.go` with the following contents. A record contains the title and completion flag, but no edit form or filter. Those belong to the page someone is using. The store allocates IDs and protects its records with a mutex because several tabs can use it. Its `All` method returns a copy, from which the mount creates fresh row values.

**How long do the stored records survive?**

This store lives in the server process's memory. It keeps records across browser reloads while that process runs; restarting the server empties it.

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

## Share the store through the mount

**How do you give every mount access to the same store?**

Replace `main.go` with the following file. `newStore()` runs once when the server starts. The mount is a function literal in `main`, so it uses `st` directly: every mount reads the same store, and the mount keeps its single `live.Ctx` parameter.

**Why should the mount load records rather than create them?**

The mount runs more than once for one tab, so a mount that created records would create them twice. Load records in the mount; create them in the Add handler.

> <span style="color:red">**NEW CODE**</span>
>
> **Under the hood**
>
> **When does the mount run?**
>
> The server runs the mount for the page request, renders the HTML and sends it. The client script then connects the socket and joins the page, and the server runs the mount again for that connection. `lv.Connected()` is false in the first run and true in the second, so a mount can keep an expensive step for the connected run alone. Both runs read the store here.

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

## Write changes to both places

**Which page code does the store replace?**

Replace `todos.go` with the following complete file. Remove the old `mountTodos` function and page ID counter as part of that replacement: the mount in `main` now loads the todos, and the store allocates their IDs.

**How do handlers update both the displayed page and the stored records?**

Handlers still update page state so the next render shows the result. They also update the store so a later mount can load it. A row receives the store when `newTodo` constructs it; its `Toggle` and `Save` methods can therefore save their own records. Deleting rows and performing bulk changes remain page operations.

**Which state should remain outside the stored record?**

`record()` deliberately omits `Editing` and `Edit`. Saving a title stores the result of editing, not the browser interaction that produced it. The filter also starts at All for each fresh page.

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

## Keep the template focused on page state

**Does the template need access to the store?**

Use the following complete `todos.templ`. Its bindings still read page and row fields and call their handlers. The store does not appear in the template: a render describes the state already loaded for this page.

**What happens to the existing form behavior?**

This keeps the form behavior you built earlier. The new-todo form clears after a successful Add, each editor initializes from its row's title, and invalid drafts stay separate from saved records.

`todos.templ`:

```go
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

## Distinguish loading from synchronization

**Does sharing a store automatically update every open tab?**

Every tab uses the same store, but each connected tab still has its own page state. Adding a todo in one tab does not automatically update another tab's already displayed list. Reload that second tab to mount it again and load the current records.

**What happens to a half-typed title when the connection drops?**

The new-todo form gets its text back when the client reconnects. A row's editor does not come back: the mount builds every row with `Editing` false, so an open editor closes and its draft is gone.

> <span style="color:red">**NEW CODE**</span>
>
> **Under the hood**
>
> **What does a reconnect do?**
>
> When the socket drops, the client keeps the page as it is and joins again once the connection is back. The join runs the mount again, so the tab gets a fresh page state loaded from the store. The client then sends the inputs of each form on the page as a change event, and the new state's form gets the text back. livegen gives every form the `id` and the `phx-change` the client needs for this. The edit form is absent from the new render, since `Editing` is false, so its text has nowhere to return to.

## Reload a saved list

**How do you run the application with its shared store?**

Stop the server, then run these commands from your TodoMVC project directory:

```bash
go tool livegen
go run .
```

**How can you check that saved changes survive a browser reload?**

Open [localhost:4000](http://localhost:4000). The new store starts empty. Add “Buy milk,” complete it, and reload: the row remains completed. Edit its title and reload again to see the saved title.

**How can you check the limits of shared storage?**

Open a second tab, then add a todo in the first. The second tab keeps its existing view until you reload it. Finally, restart the server and reload: the list is empty because this example stores records only in memory.

## Review

**What should you take from this chapter?**

- A mount loads records into a fresh page state for each request and connection.
- A mount written as a closure in `main` reads the store that `main` creates.
- Handlers update page state for the current view and the store for later mounts.
- Shared records do not automatically synchronize already connected tabs.
- A fresh mount resets editing mode; form text recovery does not reopen conditional editors.

**What can you explore next?**

Next, [look at the remaining building blocks](13-next-steps.md) for extending your application.
