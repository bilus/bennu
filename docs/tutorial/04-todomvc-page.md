# Display a todo list

**What will you build?**

Build a styled TodoMVC page with two todos, so the next event has something useful to change.

## Create the project

**How do you start a separate TodoMVC project?**

Stop the counter with Ctrl-C. From the directory that contains `counter`, create a separate project. The counter stays available if you want to compare the two applications.

Terminal:

```bash
mkdir todomvc && cd todomvc
go mod init example.com/todomvc
go get github.com/bilus/live-templ
go get -tool github.com/bilus/live-templ/cmd/livegen
```

**How does this page differ from the counter?**

Go creates the module and installs the library and generator. As before, write the page state, its mount function and its template. The difference is the state: a list needs an identity and a title for each item, rather than a single count.

## Give each item a stable identity

Create `todos.go`:

```go
package main

import "github.com/bilus/live-templ/live"

type todos struct {
	Items []*todo
	next  int
}

type todo struct {
	ID    string
	Title string
	Done  bool
}

func mountTodos(lv live.Ctx) (*todos, error) {
	return &todos{
		Items: []*todo{
			{ID: "1", Title: "Buy milk"},
			{ID: "2", Title: "Read a book"},
		},
		next: 2,
	}, nil
}
```

**Why does each todo need an ID independent of its position?**

`Items` holds pointers to the todos. Each item has an ID independent of its position in the slice: “Read a book” keeps ID `2` even if you remove the item before it. The `next` counter will give new items distinct IDs when you add the form.

**Do tabs share their todos, and does a reload preserve them?**

Every tab gets its own page state. Mount supplies the same two initial todos for each tab; changing a connected page will change that tab's state. Reloading will construct the initial state again.

## Render the items

Create `todos.templ`:

```go
package main

import "github.com/bilus/live-templ/live"

templ todosPage(lv live.Ctx, s *todos) {
	<section class="todoapp">
		<header class="header">
			<h1>todos</h1>
			<input class="new-todo" placeholder="What needs to be done?" autofocus/>
		</header>
		if len(s.Items) > 0 {
			<section class="main">
				<ul class="todo-list">
					for _, t := range s.Items {
						<li id={ "todo-" + t.ID }>
							<div class="view">
								<label>{ t.Title }</label>
							</div>
						</li>
					}
				</ul>
			</section>
			<footer class="footer">Your todos</footer>
		}
	</section>
}
```

**How does the template display and identify each todo?**

The `for` repeats the row markup for each item. Give its root element an `id` built from the item's ID. The title describes what to do; the ID identifies which todo it is, even when its title changes.

**What appears when the list is empty, and does the input work yet?**

The `if` controls the list and footer together. With no items, neither appears. These constructs follow Go's familiar `for` and `if` syntax, with HTML inside their bodies. The input is ordinary markup for now; typing into it does not add an item.

> <span style="color:red">**NEW CODE**</span>
>
> **Under the hood**
>
> **How does the tree hold a loop?**
>
> The `for` is one slot. Its value holds the row markup's statics once, and one list of slot values per row: here, the row's `id` and its title. A diff after an append carries the new row's values and nothing for the rows that stayed. The rows are matched by their `id`, so a deleted row disappears and the others keep their place.
>
> **How does the tree hold a conditional?**
>
> The `if` is one slot too. While the condition holds, the slot holds a tree of its own, with the statics of the branch. When the condition fails, the slot is empty. A diff that flips the branch carries the branch's statics again; a diff while the branch stays carries only the slots that changed inside it.

## Add the page styles

Create `main.go`:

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
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/", todosPageComponent, mountTodos))
	mux.Handle(app.Assets())
	mux.Handle(app.Socket())
	log.Println("listening on http://localhost:4000")
	log.Fatal(http.ListenAndServe("localhost:4000", mux))
}
```

**How do you set the page title and load its styles?**

`WithPageTitle` sets the browser tab's title. `WithStylesheets` adds links to the document's head, so the browser loads the TodoMVC styles. The class names in the template match those styles.

**How do you register the todo page?**

The remaining setup is the same as the counter. Running livegen supplies `todosPageComponent`, which `app.Handler` pairs with `mountTodos` to serve the page.

## Open the list

Terminal, in `todomvc`:

```bash
go tool livegen
go mod tidy
go run .
```

**What should you see when you open the application?**

Open [localhost:4000](http://localhost:4000). You see the “todos” heading, an empty input and two rows. The footer appears because the page has items. The list is now a view of `Items`; the next step is to change that slice through an event.

## Review

**What should you take from this chapter?**

- A template repeats row markup for the items in page state.
- Each row needs a stable ID independent of its position or title.
- Conditional markup describes what to show for the current state.
- App options set the document title and load the stylesheets.

**What will you add next?**

Next, [connect the input to a form that adds a todo](05-adding-todos.md).
