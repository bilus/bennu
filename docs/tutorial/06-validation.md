# Validate the title before adding a todo

**What will validation change?**

Keep invalid titles in the form with an error, and add a row only after the title passes its rules.

## Require some text

**Does validation prevent an invalid form from reaching the handler?**

An empty row gives you nothing useful to complete. Add a rule to the form, then let `Add` check the result before changing the list. Validation records errors before the submit handler runs. The handler still runs for an invalid form, so it must decide whether to proceed.

In `todos.go`, replace `todoForm` and `Add` with these definitions:

```go
type todoForm struct {
	form.Form
	Title string `form:"title" validate:"required"`
}

func (s *todos) Add(lv live.Ctx) {
	if s.New.HasErrors() {
		return
	}
	s.next++
	s.Items = append(s.Items, &todo{
		ID:    strconv.Itoa(s.next),
		Title: s.New.Title,
	})
	s.New = todoForm{}
}
```

**How does the handler preserve an invalid form for correction?**

The `required` rule reports “is required” for an empty title. `HasErrors()` checks whether the form has any validation errors. Returning early preserves both the list and the submitted form, so you can correct the input. A successful submission still appends the item and clears the form.

## Show the error while correcting the input

**How can the form validate while you correct the input?**

A rejected submission needs an explanation beside the field. Add an explicit change handler to validate while the input changes, rather than waiting for another submit.

In `todos.go`, add this method after `todoForm`:

```go
func (f *todoForm) Changed(lv live.Ctx) {}
```

**Why is the change handler empty, and which fields get validated?**

The empty body is intentional. The form's rules run before `Changed`, so the method needs no extra work for this application. Change events validate the inputs the person has touched; a submit validates every input. This distinction matters in a larger form, where untouched fields should not all complain as soon as typing begins.

In `todos.templ`, replace the entire form in the header:

```go
<form id="new-todo" for={ s.New } phx-change={ s.New.Changed(lv) } phx-submit={ s.Add(lv) }>
	<input class="new-todo" name="title" value={ s.New.Title } placeholder="What needs to be done?" autofocus autocomplete="off"/>
	<p class="error">{ s.New.Error("title") }</p>
</form>
```

**How do you display the current field error?**

`Error("title")` returns the field's first error, or an empty string when there is none. The paragraph therefore describes the current form state, just as the list describes `Items`. You do not need a separate flag to decide when an error exists.

> <span style="color:red">**NEW CODE**</span>
>
> **Under the hood**
>
> **When do the rules run?**
>
> On every change event and every submit event, in the entry's second step, before the handler. A change event marks the inputs the user has not touched yet, and the rules skip those, so an untouched input shows no error. A submit validates every input. The handler runs either way, which is why `Add` checks `HasErrors()` itself.
>
> **What happens to an error while the handler runs?**
>
> `form.Update` drops an input's old error when the handler changes that input's field, and keeps an error the handler adds with `AddError`. `Add` changes no field of an invalid form, so its errors stay for the next render.

## Reject titles made only of spaces

**How do you reject a title made only of spaces?**

The required rule accepts a nonempty string of spaces. That string still does not name a task. Add a `Validate` method for this application-specific rule. It runs after the tag rules and records an error with `AddError`.

In `todos.go`, add `"strings"` to the import block and add this method:

```go
func (f *todoForm) Validate() {
	if f.Title != "" && strings.TrimSpace(f.Title) == "" {
		f.AddError("title", "cannot be only spaces")
	}
}
```

**How do the required rule and custom rule work together?**

The first condition leaves an empty title to the required rule. The second identifies a title whose only characters are whitespace. Both checks belong to the form; `Add` can use the same `HasErrors` guard regardless of which rule failed.

**How do you remove surrounding whitespace before saving?**

For a valid title, remove surrounding whitespace before storing it. In `Add`, replace the item construction with:

`todos.go`, inside `Add`:

```go
s.Items = append(s.Items, &todo{
	ID:    strconv.Itoa(s.next),
	Title: strings.TrimSpace(s.New.Title),
})
```

**How does trimming a title differ from rejecting a blank title?**

Entering “  Call the dentist  ” now creates “Call the dentist”. Trimming a valid title and rejecting a blank title serve different purposes: the first cleans up saved text, while the second prevents an unusable item.

## Try the three cases

**How do you run the updated application?**

Stop the server and run these commands in `todomvc`.

Terminal:

```bash
go tool livegen
go run .
```

**How can you check empty, whitespace-only and valid titles?**

Open [localhost:4000](http://localhost:4000). Submit an empty title to see “is required”. Enter only spaces to see “cannot be only spaces”. Neither adds a row. Enter a real title and submit it: the row appears, the input clears and the error disappears with the old form state.

## Review

**What should you take from this chapter?**

- Validation records errors before your submit handler runs; the handler decides whether to save.
- Tag rules handle common checks, and `Validate` adds application-specific rules.
- An explicit change handler enables validation while the form changes.
- The form supplies both the input text and the error shown beside it.

**What will you add next?**

Next, [complete and delete individual todos](07-toggle-and-delete.md).
