# Complete and delete individual todos

**How will an event select the todo to change?**

Use each row's ID to tell a page handler which todo to change.

## Select an item in the handler

**How can the same handler change different todos?**

“Buy milk” and “Read a book” need separate checkboxes, but they can share a handler. The distinction comes from an event argument. The counter's Set buttons supplied literal numbers; a row supplies its own `t.ID`.

In `todos.go`, add `"slices"` to the import block and add these methods:

```go
func (s *todos) Toggle(lv live.Ctx, id string) {
	for _, t := range s.Items {
		if t.ID == id {
			t.Done = !t.Done
			return
		}
	}
}

func (s *todos) Destroy(lv live.Ctx, id string) {
	s.Items = slices.DeleteFunc(s.Items, func(t *todo) bool {
		return t.ID == id
	})
}
```

**How do the handlers select a todo after rows are removed?**

`Toggle` finds the matching item and reverses `Done`. `Destroy` removes the matching pointer from the slice. Neither method depends on a row's position. If you delete the first row, the remaining row still has the same ID and the same checkbox behavior.

**Why do these handlers belong to the page for now?**

The page owns `Items`, so it can remove items from the list. For now it also finds the todo to toggle. Later you will move that smaller operation onto the todo itself.

## Describe the completed appearance

**How do you derive a completed row’s style from its state?**

The stylesheet marks a completed row through its `completed` class. Derive that class from `Done` rather than storing another value that each handler would need to update.

Add this function to `todos.go`:

```go
func rowClass(t *todo) string {
	if t.Done {
		return "completed"
	}
	return ""
}
```

**How do the checkbox and row style stay consistent?**

A row's state now controls its appearance in two places: `Done` determines whether the checkbox is checked, and `rowClass` determines the row's style. Both use the same value. The handler changes that value; the template describes what the resulting page looks like.

In `todos.templ`, replace the `<li>` element inside the `for` loop:

```go
<li id={ "todo-" + t.ID } class={ rowClass(t) }>
	<div class="view">
		<input class="toggle" type="checkbox" checked?={ t.Done } phx-click={ s.Toggle(lv, t.ID) }/>
		<label>{ t.Title }</label>
		<button class="destroy" phx-click={ s.Destroy(lv, t.ID) }></button>
	</div>
</li>
```

**How does the checkbox display state and select an action?**

`checked?={ t.Done }` is templ's boolean attribute syntax: it includes `checked` when the expression is true. The click binding gives `Toggle` the ID from this row. Rendering the checkbox does not call the method; clicking it selects the method and its argument.

**How does the delete button select the same todo?**

The delete button uses the same argument with a different handler. Its `destroy` class provides the TodoMVC delete control.

> **Under the hood**
>
> **How does a shared handler receive different IDs?**
>
> livegen turns `s.Destroy(lv, t.ID)` into an event binding with `phx-value-id={ t.ID }`. The parameter name `id` supplies the attribute suffix. The generated expression uses `live.Arg[string](t.ID)`, so Go checks that the row's ID has the expected type. Each button therefore identifies its own item while using the same `Destroy` method.

## Change and remove a row

**How do you run the updated application?**

Stop the server, then run these commands in `todomvc`.

Terminal:

```bash
go tool livegen
go run .
```

**What should happen when you toggle and delete a row?**

Open [localhost:4000](http://localhost:4000). Check “Buy milk”: its checkbox becomes checked and its title receives the completed style. Click again to return it to active. Hover over “Read a book” and click its delete control; only that row disappears.

**What happens when you remove the last todo and add another?**

Delete the remaining row to see the earlier `if` hide the list and footer. Add a title through the form and they return. The existing conditional already covers both cases because it describes the current slice length.

## Review

**What should you take from this chapter?**

- A row can supply an event argument from its state, just as a button can supply a literal.
- Stable IDs let handlers select items without relying on slice positions.
- Checkbox state and CSS classes can derive from the same Go field.
- Removing an item changes the slice; the template determines which markup remains.

**What will you add next?**

Next, [filter the list and change several items at once](08-filters.md).
