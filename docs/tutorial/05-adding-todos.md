# Add a todo through a form

**What will the form do?**

Submit a title, append a todo and clear the input for the next item.

## Describe the input in Go

**What needs to happen to add a todo?**

The list already displays `Items`. Adding “Call the dentist” therefore needs two steps: read the submitted title and append an item. A form connects the HTML input to a Go field so the handler can work with the submitted value.

Replace `todos.go` with this version:

```go
package main

import (
	"strconv"

	"github.com/bilus/live-templ/form"
	"github.com/bilus/live-templ/live"
)

type todos struct {
	New   todoForm
	Items []*todo
	next  int
}

type todo struct {
	ID    string
	Title string
	Done  bool
}

type todoForm struct {
	form.Form
	Title string `form:"title"`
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

func (s *todos) Add(lv live.Ctx) {
	s.next++
	s.Items = append(s.Items, &todo{
		ID:    strconv.Itoa(s.next),
		Title: s.New.Title,
	})
	s.New = todoForm{}
}
```

**How does the form associate an HTML input with page state?**

`todoForm` embeds `form.Form`, which keeps the input text and form errors. The tag `form:"title"` associates `Title` with an input named `title`. The page's `New` field keeps this form's state alongside the existing items.

**How does the handler add an item and clear the form?**

`Add` reads `s.New.Title`, creates a distinct ID and appends the item. Assigning `todoForm{}` replaces the form with an empty value. That clears its input text and errors; it does not remove the item you just appended.

## Bind the input and submit event

In `todos.templ`, replace the entire `<header class="header">` element:

```go
<header class="header">
	<h1>todos</h1>
	<form id="new-todo" for={ s.New } phx-submit={ s.Add(lv) }>
		<input class="new-todo" name="title" value={ s.New.Title } placeholder="What needs to be done?" autofocus autocomplete="off"/>
	</form>
</header>
```

**How does the submitted title reach the Go field?**

On a form, `for={ s.New }` identifies the struct that receives the submitted inputs. The input's `name` matches the field tag, while `value={ s.New.Title }` displays the text kept by the form. The form supplies the submitted title before `Add` runs.

**What happens when you submit the form?**

Pressing Enter submits the form. As with a click binding, `phx-submit={ s.Add(lv) }` names the handler for that future event; rendering the template does not call `Add`. After the handler changes the state, the server renders the page again. The existing list now includes the new item, and the input shows the empty form.

> **Under the hood**
>
> **Why does `value={ s.New.Title }` use a form binding instead of simply printing a field?**
>
> livegen rewrites it as `value={ s.New.Text("title") }`. A form keeps input text separately from the parsed field, so text that cannot be parsed can remain visible for correction. Here the field is a string, but the same form behavior supports typed inputs. Replacing `s.New` clears that saved text, which is why the input empties after a successful add.
>
> <span style="color:red">**NEW CODE**</span>
>
> **How does the submit reach `Add` with the title?**
>
> livegen writes the form's bindings with the form's identity, which is the field's name:
>
> ```go
> <form id="new-todo" for={ live.For(lv.WithID("New"), s.New) } phx-submit={ live.On(lv.WithID("New"), s.Add) }>
> ```
>
> The event name is `New/todos:Add`. A submit sends every input, URL-encoded:
>
> ```json
> ["4","14","lv:phx-F1a2","event",{"type":"form","event":"New/todos:Add","value":"title=Buy+milk"}]
> ```
>
> The generated entry decodes the inputs into `s.New`, runs the form's rules, then runs `Add` inside `form.Update`, which writes the text of any field the handler changed:
>
> ```go
> "New/todos:Add": func(lv live.Ctx, e_g1 live.Event) error {
> 	if err_g1 := form.Decode(&s.New, e_g1); err_g1 != nil {
> 		return err_g1
> 	}
> 	if err_g2 := form.Validate(&s.New); err_g2 != nil {
> 		return err_g2
> 	}
> 	return form.Update(&s.New, func() {
> 		s.Add(lv.WithID("New"))
> 	})
> },
> ```
>
> There are no rules yet, so the second step records nothing. The next chapter gives it work.

## Add a third row

**How do you run the updated application?**

Stop the running server with Ctrl-C, then run these commands in `todomvc`.

Terminal:

```bash
go tool livegen
go run .
```

**What should happen when you submit a title?**

Open [localhost:4000](http://localhost:4000), type “Call the dentist” and press Enter. The third row appears immediately and the input clears. Add another title to see the same handler update the same list again.

**What happens if you submit an empty title?**

Now submit the empty input. The application adds a blank row: the handler accepts every title, and no rule yet says otherwise. Leave that behavior visible for now. The next chapter will make a form error prevent this change to `Items`.

## Review

**What should you take from this chapter?**

- A form associates named HTML inputs with fields in a Go struct.
- The submit handler receives the form's submitted values before changing page state.
- Updating the slice updates the list already described by the template.
- Replacing a form with an empty struct clears its input text and errors.

**What will you change next?**

Next, [reject empty and whitespace-only titles](06-validation.md).
