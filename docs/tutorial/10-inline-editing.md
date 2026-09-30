# Edit a title and save with Enter

**What will you be able to do with a todo title?**

Add an edit form to each row so you can double-click a title, change it, and save with Enter.

## Keep the draft beside the title

**Why keep the draft separate from the saved title?**

Editing “Buy milk” needs two values: the saved title the row displays, and the text you are still changing. Keep them separate so an invalid draft cannot replace the title.

**What state does each row need for editing?**

In `todos.go`, replace the `todo` type with the following definition. Leave the existing `todoForm` type and its validation methods unchanged. `Editing` controls whether the row displays its editor, while `Edit` holds the draft and its errors. Every row gets its own form value, even though all the forms use the same Go type.

`todos.go`:

```go
type todo struct {
	ID      string
	Title   string
	Done    bool
	Editing bool
	Edit    todoForm
}
```

## Initialize and save the draft

**How do you open the editor with the current title?**

Add these methods to `todos.go`. `StartEdit` opens the editor with the current title. Use `form.New` to initialize an existing value: it prepares the input text from the form's fields. An empty form, as used when clearing the new-todo input, would instead show empty inputs.

**Why does the save handler check both errors and editing state?**

`Save` checks the form before replacing the title. A submit handler runs even when validation records errors, so this check remains necessary. The `Editing` check also limits saving to an open editor; it becomes useful when several browser events can request a save.

`todos.go`:

```go
// StartEdit opens the edit form with the current title.
func (t *todo) StartEdit(lv live.Ctx) {
	t.Editing = true
	t.Edit = form.New(todoForm{Title: t.Title})
}

// Save replaces the title when the edit form is valid.
func (t *todo) Save(lv live.Ctx) {
	if !t.Editing || t.Edit.HasErrors() {
		return
	}
	t.Title = strings.TrimSpace(t.Edit.Title)
	t.Editing = false
}
```

## Show the editor for the selected row

**How do double-click and Enter open and save the editor?**

Replace the `<li>` inside the loop in `todos.templ`. Double-clicking the label calls `StartEdit`. The next render includes the form because `Editing` is true. Pressing Enter submits that form to `Save`.

**How does each edit form validate its own draft?**

The form uses the same title rules as the new-todo form. Its change handler validates while you type, and its error paragraph explains why an invalid title cannot replace the old one. The input gets its own row's draft through `t.Edit.Title`.

`todos.templ`:

```go
<li id={ "todo-" + t.ID } class={ rowClass(t) }>
	<div class="view">
		<input class="toggle" type="checkbox" checked?={ t.Done } phx-click={ t.Toggle(lv) }/>
		<label phx-dblclick={ t.StartEdit(lv) }>{ t.Title }</label>
		<button class="destroy" phx-click={ s.Destroy(lv, t.ID) }></button>
	</div>
	if t.Editing {
		<form id={ "edit-" + t.ID } for={ t.Edit } phx-change={ t.Edit.Changed(lv) } phx-submit={ t.Save(lv) }>
			<input class="edit" name="title" value={ t.Edit.Title }/>
			<p class="error">{ t.Edit.Error("title") }</p>
		</form>
	}
</li>
```

> <span style="color:red">**NEW CODE**</span>
>
> **Under the hood**
>
> **Where does the edit form's submit go?**
>
> The edit form sits in a row, so its identity has two parts: the row's `id` and the field's name. The event name is `todo-3/Edit/todo:Save`. The server finds the row through the page's `DispatchTarget`, and the row's table holds the entry, which decodes into `t.Edit`, runs the rules, and calls `t.Save` inside `form.Update`. This entry and the new-todo form's `New/todos:Add` share `todoForm`, but each decodes into its own field.
>
> **What does `form.New` do?**
>
> A form struct keeps the text of each input beside its field. `form.New(todoForm{Title: t.Title})` fills that text from the field, so the input shows the title. The empty struct that `Add` assigns has no text, so its input shows nothing.

**How do you style a row that is both completed and being edited?**

Replace `rowClass` in `todos.go` so the TodoMVC stylesheet shows the editor while editing. Completion and editing are independent: a completed todo can also be in editing mode, so the function can return both classes.

`todos.go`:

```go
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
```

## Change a title

**How do you run the updated application?**

Stop the server, then run these commands from the TodoMVC project directory:

```bash
go tool livegen
go run .
```

**What should happen when you save valid and invalid titles?**

Open [localhost:4000](http://localhost:4000), double-click “Buy milk,” and click inside its editor. Change the title to “Buy oat milk” and press Enter. The editor closes and the row shows the new title. Open it again and submit an empty title: the editor stays open with an error, and the saved title remains unchanged.

## Review

**What should you take from this chapter?**

- An edit form keeps a draft separate from the saved row fields.
- `form.New` initializes input text from existing values.
- A conditional template displays the editor from the row's state.
- Validation records errors; the save handler decides whether to change the title.

**What will you add next?**

Next, [add focus, blur and Escape behavior](11-editing-events.md) to finish the editor.
