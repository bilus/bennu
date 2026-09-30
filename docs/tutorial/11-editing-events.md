# Finish the editor's browser interactions

**How will you finish the editor's interactions?**

Focus the editor when it opens, save when focus leaves it, and cancel with Escape.

## Focus the new input

**How can you type immediately after opening the editor?**

Double-clicking a title opens its editor, but currently you must click again before typing. Add `autofocus` to the edit input. The browser focuses an input with this attribute when the page loads, and the live client also focuses it when the server adds it to an already open page.

**Where do you bind blur and Escape?**

In the same replacement, bind blur to `Save` and Escape to `Cancel`. Replace only the edit input inside the conditional form in `todos.templ`; keep that form's `phx-change`, `phx-submit` and error paragraph.

`todos.templ`:

```go
<input class="edit" name="title" value={ t.Edit.Title } autofocus phx-blur={ t.Save(lv) } phx-keydown={ t.Cancel(lv) } phx-key="Escape"/>
```

**Which interactions save an edit, and which key cancels it?**

The input now supports two ways to finish a valid edit. Enter submits the form; clicking outside the input sends a blur event. `phx-key="Escape"` limits the keydown binding to Escape, so ordinary typing does not cancel the editor.

## Keep blur and submit consistent

**How can blur save the draft without submitting the form?**

A blur event carries the input's text, but it is not a form event, so nothing decodes it into `t.Edit`. `Save` reads the draft that the change events decoded as you typed. The explicit `phx-change={ t.Edit.Changed(lv) }` runs the rules on each of those changes, so an emptied draft has its error recorded before blur asks `Save` to store it.

**What prevents a second save after the editor closes?**

Keep the guard at the start of `Save`. Both Enter and blur may request a save as you leave the editor. The first successful save closes it by setting `Editing` to false. Another save then returns immediately. Invalid text also leaves the editor open, because `HasErrors()` prevents replacing the title.

`todos.go`, existing `Save` method:

```go
func (t *todo) Save(lv live.Ctx) {
	if !t.Editing || t.Edit.HasErrors() {
		return
	}
	t.Title = strings.TrimSpace(t.Edit.Title)
	t.Editing = false
}
```

> **Under the hood**
> **How do submit and blur reach the same method through different event bindings?**
>
> A submit on the edit form uses a name such as `todo-3/Edit/todo:Save`. Blur on the input uses `todo-3/todo:Save`. The first identifies the form whose submitted values need decoding; the second calls the row directly. Both reach the same method, which reads `t.Edit`.
>
> **What keeps forms of the same type separate?**
>
> The page's new-todo form and every row's edit form share a Go type, but each is a separate field: `s.New` on the page, and `t.Edit` on its row. Each field keeps its own text and errors. The identities in the event names, `New` and `todo-3/Edit`, only decide which field an event decodes into.
>
> <span style="color:red">**NEW CODE**</span>
>
> **What if the edit form had no change binding?**
>
> livegen gives a form without `phx-change` one of its own, which decodes the inputs without running the rules. The draft would still be current at blur, but an emptied title would carry no error, and `Save` would store it.

## Cancel without changing the title

**How do you discard a draft without changing the saved title?**

Add `Cancel` to `todos.go`. It closes the editor without assigning the draft to `Title`. The next time you double-click the row, `StartEdit` initializes a new form from the saved title, so the abandoned draft does not reappear.

`todos.go`:

```go
// Cancel closes the edit form and keeps the title.
func (t *todo) Cancel(lv live.Ctx) { t.Editing = false }
```

**Where can you tell people how to open an editor?**

Add this footer after the closing `</section>` for `todoapp`, before the closing brace of `todosPage`, so the page tells people how to open the editor.

`todos.templ`:

```go
<footer class="info">
	<p>Double-click to edit a todo</p>
</footer>
```

## Try each way out

**How do you run the updated editor?**

Stop the server, then regenerate and run from the TodoMVC project directory:

```bash
go tool livegen
go run .
```

**How can you check focus, saving and cancellation?**

Open [localhost:4000](http://localhost:4000). Double-click “Buy milk” and type immediately: the editor has focus. Change its title and click outside to save. Open it again, type a different title, and press Escape. The editor closes with the previously saved title intact. Enter still saves valid text as before.

## Review

**What should you take from this chapter?**

- `autofocus` also applies when the server adds an input to an open page.
- Blur does not submit the form, so `Save` reads the draft the change events decoded.
- Checking `Editing` makes later save requests harmless after the editor closes.
- Canceling closes the editor without copying its draft into the title.

**What will you add next?**

Next, [store the todos outside the page state](12-loading-and-saving.md) so reloading the page keeps your records.
