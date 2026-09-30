# Give each row its own behavior

**What will moving the checkbox handler prepare you to add?**

Move the checkbox handler onto the todo that it changes, ready for adding an edit form to each row.

## Move the checkbox handler

**Why does the page’s toggle handler need an ID?**

Checking “Buy milk” currently calls the page's `Toggle` method with the todo's ID. That method finds the row and changes its `Done` field. The page needs the ID because its receiver represents the whole list.

**How do you move toggling onto the todo itself?**

Put the operation on `todo` instead. Its receiver is already the row you want to change, so the method needs no ID parameter and no search. In `todos.go`, remove `func (s *todos) Toggle(lv live.Ctx, id string)` and replace it with this method. Keep the other page methods, including `ToggleAll`.

`todos.go`:

```go
// Toggle flips the row between done and not done.
func (t *todo) Toggle(lv live.Ctx) {
	t.Done = !t.Done
}
```

**Which operations belong to the row, and which belong to the page?**

The distinction is ownership: changing a row belongs on the row; adding or removing rows belongs on the page. This gives the upcoming edit form a natural home alongside the title it edits.

## Bind the checkbox to its row

**How do you bind the checkbox to its own row?**

In `todos.templ`, replace the `<li>` inside `for _, t := range s.Visible()` with the following element. The checkbox now refers to `t.Toggle(lv)`. Keep the ID on the row's root element: it identifies this particular todo when its checkbox sends an event.

`todos.templ`:

```go
<li id={ "todo-" + t.ID } class={ rowClass(t) }>
	<div class="view">
		<input class="toggle" type="checkbox" checked?={ t.Done } phx-click={ t.Toggle(lv) }/>
		<label>{ t.Title }</label>
		<button class="destroy" phx-click={ s.Destroy(lv, t.ID) }></button>
	</div>
</li>
```

**Why does deletion remain a page operation?**

The delete button still calls `s.Destroy(lv, t.ID)`. A todo can change its own fields, but the page owns `Items`, the slice from which deletion removes it.

**Why must the list contain pointers to todos?**

Keep that slice as `[]*todo`. The loop and the handler refer to the same todo through a pointer; changing `t.Done` changes the row that the page subsequently renders. A copy would not provide that shared state.

> **Under the hood**
>
> **How does an event reach the correct row’s handler?**
>
> For the checkbox, livegen adds the row's ID to the context. A row with ID `3` produces the event name `todo-3/todo:Toggle`. The generated `DispatchTarget` on the page finds the visible row, and the row's dispatch table selects `Toggle`.
>
> **Why does the delete event still go to the page?**
>
> The delete button has a different receiver: `s`, the page. It keeps its page handler and sends the row ID as an argument. Both buttons sit inside the same element, but their receivers determine which state handles the event.

## Try the row handler

**How do you run the updated application?**

From your TodoMVC project directory, generate the template and restart the application. Stop the previous server with Ctrl-C first.

```bash
go tool livegen
go run .
```

**How can you check that moving the handler preserves the behavior?**

Open [localhost:4000](http://localhost:4000). Check “Buy milk,” select Completed, then uncheck it. The row disappears from that filtered view, and the count updates. Select All and delete it. The application behaves as before, with each operation now attached to the state it changes.

## Review

**What should you take from this chapter?**

- A method on a row changes that row without receiving its ID as an argument.
- The row's root ID distinguishes it from other rows of the same type.
- Pointers let the list and its handlers share the same row state.
- The page still owns operations that change the list.

**What will you add next?**

Next, [give each row an edit form](10-inline-editing.md) and save a new title with Enter.
