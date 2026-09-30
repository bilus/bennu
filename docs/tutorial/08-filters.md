# Filter the list and apply bulk actions

**What will filtering let you display?**

Show a selection of your todos while keeping the complete list in page state.

## Choose which items to display

**Where do you keep the selected filter and the complete list?**

After completing “Buy milk”, choose Active to concentrate on the remaining work. A filter changes which items you see, without deleting the hidden items. Keep that selection in `Filter`, and derive the visible slice from `Items` whenever the page renders.

In `todos.go`, replace the `todos` definition:

```go
type todos struct {
	New    todoForm
	Items  []*todo
	Filter string
	next   int
}
```

In `mountTodos`, add `Filter: "all",` to the returned `todos` value, alongside `Items` and `next`. Then add these methods to `todos.go`:

```go
func (s *todos) SetFilter(lv live.Ctx, filter string) { s.Filter = filter }

func (s *todos) Visible() []*todo {
	switch s.Filter {
	case "active":
		return slices.DeleteFunc(slices.Clone(s.Items), func(t *todo) bool { return t.Done })
	case "completed":
		return slices.DeleteFunc(slices.Clone(s.Items), func(t *todo) bool { return !t.Done })
	}
	return s.Items
}
```

**How does filtering preserve the original todos?**

For a filtered view, `Visible` clones the slice before removing unwanted entries. That leaves `Items` intact. The cloned slice still points to the same todos, so toggling a visible item changes the item the page already owns.

## Derive the counts and labels

**Why derive footer values instead of storing them?**

The footer needs an active count, a singular or plural label, and a selected filter. These values follow from existing state. Keeping them in methods means `Add`, `Destroy` and `Toggle` do not each need to maintain extra fields.

Add these functions to `todos.go`:

```go
func (s *todos) Left() int {
	n := 0
	for _, t := range s.Items {
		if !t.Done {
			n++
		}
	}
	return n
}

func (s *todos) LeftLabel() string {
	if s.Left() == 1 {
		return "item left"
	}
	return "items left"
}

func (s *todos) AllDone() bool { return len(s.Items) > 0 && s.Left() == 0 }

func (s *todos) HasDone() bool { return s.Left() < len(s.Items) }

func filterClass(current, filter string) string {
	if current == filter {
		return "selected"
	}
	return ""
}
```

**What do the count methods tell the template?**

`Left` counts across the complete list, regardless of the selected filter. `AllDone` and `HasDone` use the same count to answer different questions: whether every item is complete, and whether there is anything to clear. Their answers will control a checkbox and a button in the template.

## Change all the items

Add these methods to `todos.go`:

```go
func (s *todos) ToggleAll(lv live.Ctx) {
	done := !s.AllDone()
	for _, t := range s.Items {
		t.Done = done
	}
}

func (s *todos) ClearCompleted(lv live.Ctx) {
	s.Items = slices.DeleteFunc(s.Items, func(t *todo) bool { return t.Done })
}
```

**How do the bulk handlers change the list?**

`ToggleAll` calculates its target value before changing any item. If all items are complete, it makes them active; otherwise it completes all of them. `ClearCompleted` removes completed items from the owned list.

**Do bulk actions affect todos hidden by the filter?**

Both operations use `Items`, so they affect the whole list even when the filter hides some rows. A filtered view decides what appears on the page. Each handler decides which stored items its operation affects.

## Connect the controls

Replace `todos.templ` with this version:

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
								<input class="toggle" type="checkbox" checked?={ t.Done } phx-click={ s.Toggle(lv, t.ID) }/>
								<label>{ t.Title }</label>
								<button class="destroy" phx-click={ s.Destroy(lv, t.ID) }></button>
							</div>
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
}
```

**Why does an empty filtered view still show the footer?**

The loop now ranges over `s.Visible()`. The surrounding `if` still checks `Items`, so an empty filtered view keeps the footer available: you can choose another filter without adding an item.

**How do filter links change the selection?**

Each filter link supplies a literal string to `SetFilter`. That handler selects the filter; the `href` fragments do not initialize `Filter` from the URL. Mount still starts with `"all"`. The `for` on the toggle-all label retains its ordinary HTML meaning, associating the label with the checkbox.

> **Under the hood**
>
> **What happens to hidden rows?**
>
> When the filter changes, the server's diff removes or adds rows by their IDs. The todo objects remain in `Items`; selecting All displays them again. Filtering changes the rendered list, while deleting changes the application state that list comes from.

## Try a filtered bulk change

**How do you run the updated application?**

Stop the server and run these commands in `todomvc`.

Terminal:

```bash
go tool livegen
go run .
```

**What should happen when you apply a bulk action through a filter?**

Open [localhost:4000](http://localhost:4000). Complete “Buy milk” and select Active. Only “Read a book” remains visible, and the footer says “1 item left”. Click toggle-all: the active view becomes empty. Select Completed to see both items, then click Clear completed to remove them. The list and footer disappear until you add another title.

## Review

**What should you take from this chapter?**

- A filter derives a view of the owned list without removing its items.
- Derived counts and labels stay consistent as handlers change the underlying state.
- Bulk handlers choose their scope explicitly; these operate on all items.
- A template can keep navigation visible even when its current selection has no rows.

**What will you add next?**

Next, [give each row responsibility for its own changes](09-row-state.md).
