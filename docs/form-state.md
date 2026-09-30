# Form state options

## Option: an embedded Form, decoded before a handler and encoded after it

A form struct embeds `form.Form`. The embedded `Form` holds the editing state:
the text of each input, its validation error, and its `_unused_` marker. The
tagged fields hold the decoded values. The template renders the texts, and
livegen keeps them consistent with the fields.

### Rules

- An entry with a decode target decodes the event into the form before it calls
  the handler, as it does today.
- The entry keeps a copy of the form right after the decode. After the handler,
  `form.Encode` writes into the texts every tagged field that differs from the
  copy. A malformed text, such as "forty" in the age input, stays in its input
  unless the handler overwrote the field.
- An entry whose state has a form field takes the copy and encodes even without
  a decode. A `phx-click` handler that resets the form therefore renders empty
  inputs.
- After `mount`, the framework calls a generated method that encodes every form
  field, so the page renders the loaded values.
- An optional number is a `*int`. Nil encodes as an empty text, and an empty
  text decodes to nil. A plain `int` always holds a value, and a zero encodes
  as "0".
- The template renders the texts, so the library does not need `form.Value`.

### Syntax sugar

| Written                   | Rewritten                            |
|---------------------------|--------------------------------------|
| `for={ s.Profile }`       | `for={ live.For(lv, s.Profile) }`    |
| `phx-submit={ s.Save }`   | `phx-submit={ live.On(lv, s.Save) }` |
| `value={ s.Profile.Age }` | `value={ s.Profile.Text("age") }`    |
| `@lastSignup(&s.Last)`    | `@lastSignup(lv, &s.Last)`           |

`phx-change` and `phx-click` follow the `phx-submit` row. The `value` rewrite
takes `age` from the tag of `Age` in the form of the `for` attribute.
`checked?={ s.Profile.Agree }` stays as written, and the `CheckboxHiddenInput`
transform adds the hidden input.

### Example

```templ
package main

import "github.com/bilus/live-templ/live"

templ signupPage(lv live.Ctx, s *signup) {
	<form id="signup" for={ s.Profile } phx-change={ s.Profile.Validate } phx-submit={ s.Save }>
		<label>Email <input name="email" value={ s.Profile.Email }/></label>
		<span class="error">{ s.Profile.Error("email") }</span>
		<label>Age <input name="age" value={ s.Profile.Age }/></label>
		<span class="error">{ s.Profile.Error("age") }</span>
		<label><input type="checkbox" name="agree" checked?={ s.Profile.Agree }/> I agree</label>
		<span class="error">{ s.Profile.Error("agree") }</span>
		<button type="submit">Sign up</button>
		<button type="button" phx-click={ s.Clear }>Clear</button>
	</form>
	@lastSignup(&s.Last)
}

templ lastSignup(lv live.Ctx, l *last) {
	<p>Last signup: { l.Email } <button phx-click={ l.Forget }>Forget</button></p>
}
```

```go
package main

import (
	"strings"

	"github.com/bilus/live-templ/form"
	"github.com/bilus/live-templ/live"
)

// signup is the page state: the signup form and the last saved signup.
type signup struct {
	Profile profile
	Last    last
}

// profile is the signup form, one tagged field per input.
type profile struct {
	form.Form
	Email string `form:"email"`
	Age   *int   `form:"age"`
	Agree bool   `form:"agree"`
}

// last is the email of the last saved signup.
type last struct {
	Email string
}

func newProfile(email string, age int) profile {
	return profile{Email: email, Age: &age, Agree: true}
}

func newLast(email string) last { return last{Email: email} }

// Validate checks each used input.
func (p *profile) Validate(lv live.Ctx) {
	if p.Used("email") && !strings.Contains(p.Email, "@") {
		p.AddError("email", "must contain @")
	}
	if p.Used("age") && !p.Malformed("age") {
		switch {
		case p.Age == nil:
			p.AddError("age", "is required")
		case *p.Age < 18:
			p.AddError("age", "must be 18 or older")
		}
	}
	if p.Used("agree") && !p.Agree {
		p.AddError("agree", "must be accepted")
	}
}

// Save stores a valid signup and starts a new form.
func (s *signup) Save(lv live.Ctx) {
	s.Profile.Validate(lv)
	if s.Profile.HasErrors() {
		return
	}
	s.Last = newLast(s.Profile.Email)
	s.Profile = profile{}
}

// Clear starts a new form.
func (s *signup) Clear(lv live.Ctx) { s.Profile = profile{} }

// Forget drops the last signup.
func (l *last) Forget(lv live.Ctx) { *l = last{} }

// mountSignup starts with an empty form.
func mountSignup(lv live.Ctx) (*signup, error) { return &signup{}, nil }

// mountEdit starts with a stored user's values in the form.
func mountEdit(lv live.Ctx) (*signup, error) {
	u, err := users.Find(lv, lv.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return &signup{Profile: newProfile(u.Email, u.Age)}, nil
}
```

`users` stands for the application's store.

### What livegen writes around a handler

```go
"signup:Save": func(lv live.Ctx, e live.Event) error {
	if err := form.Decode(&s.Profile, e); err != nil {
		return err
	}
	decoded := s.Profile
	s.Save(lv)
	form.Encode(&s.Profile, decoded)
	return nil
},
```

### Trade-offs

For:

- A handler updates a field with a plain assignment, and the input shows the new
  value.
- The form lives in the page state, as a Phoenix form lives in the socket's
  assigns.
- The template has one source for each input's text.

Against:

- Every handler runs inside two generated steps, and the reader has to learn the
  changed-field rule.
- A `*int` field needs nil checks in handlers, and `Decode` needs support for
  pointer fields.
- An emptied age gets "is required" from `Validate` instead of "must be a whole
  number" from `Decode`, so the signup spec changes.

### Considered: form state in `lv`

A handler would call `lv.DecodeForm(&s.Profile)` and return on an error, as with
Gin's `ShouldBind`. The typed text and the validation errors still have to
survive a render caused by another event, so `lv` would read them from storage
in the page's process, keyed by form name. Templates and handlers would reach
that state by name, not by type, and a handler that returns the decode error
crashes the process once handlers return errors.

## Option: a Field per input, with no embedded Form

A form struct holds one `form.Field[T]` per input, tagged with the input's name.
Each `Field` holds its own editing state next to its value: the input's text,
its validation error, whether the text is malformed, and whether the client
counts the input as used. A `Field` also records whether it holds a value, so
the struct does not need an embedded `Form` or pointer fields.

### Rules

- An entry with a decode target decodes the event into the fields before it calls
  the handler. Each field takes its input's text, its `_unused_` marker, and the
  parsed value of a well-formed text. For a malformed text, the field keeps its
  previous value and records the parse error, as today.
- A handler changes a field with `Set`, which writes the value and the text
  together. No encode runs after the handler, so the generated entry stays as it
  is today.
- A zero `Field` does not hold a value and renders an empty input.
  `form.NewField(v)` holds `v`, so a mount that loads a stored 0 renders "0".
- `form.HasErrors(&s.Profile)` reads every field of the form, which takes
  reflection over the struct.
- Assigning a new form, such as `s.Profile = profile{}`, resets every field's
  text, value and validation error.

### Syntax sugar

| Written                        | Rewritten                            |
|--------------------------------|--------------------------------------|
| `for={ s.Profile }`            | `for={ live.For(lv, s.Profile) }`    |
| `phx-submit={ s.Save }`        | `phx-submit={ live.On(lv, s.Save) }` |
| `value={ s.Profile.Age }`      | `value={ s.Profile.Age.Text() }`     |
| `checked?={ s.Profile.Agree }` | `checked?={ s.Profile.Agree.Get() }` |
| `@lastSignup(&s.Last)`         | `@lastSignup(lv, &s.Last)`           |

`phx-change` and `phx-click` follow the `phx-submit` row. The `value` and
`checked?` rewrites depend only on the type of the expression, a `form.Field`,
and a template without the sugar calls `Text()` and `Get()` itself.

### Example

```templ
package main

import "github.com/bilus/live-templ/live"

templ signupPage(lv live.Ctx, s *signup) {
	<form id="signup" for={ s.Profile } phx-change={ s.Profile.Validate } phx-submit={ s.Save }>
		<label>Email <input name="email" value={ s.Profile.Email }/></label>
		<span class="error">{ s.Profile.Email.Error() }</span>
		<label>Age <input name="age" value={ s.Profile.Age }/></label>
		<span class="error">{ s.Profile.Age.Error() }</span>
		<label><input type="checkbox" name="agree" checked?={ s.Profile.Agree }/> I agree</label>
		<span class="error">{ s.Profile.Agree.Error() }</span>
		<button type="submit">Sign up</button>
		<button type="button" phx-click={ s.Clear }>Clear</button>
	</form>
	@lastSignup(&s.Last)
}

templ lastSignup(lv live.Ctx, l *last) {
	<p>Last signup: { l.Email } <button phx-click={ l.Forget }>Forget</button></p>
}
```

```go
package main

import (
	"strings"

	"github.com/bilus/live-templ/form"
	"github.com/bilus/live-templ/live"
)

// signup is the page state: the signup form and the last saved signup.
type signup struct {
	Profile profile
	Last    last
}

// profile is the signup form, one field per input.
type profile struct {
	Email form.Field[string] `form:"email"`
	Age   form.Field[int]    `form:"age"`
	Agree form.Field[bool]   `form:"agree"`
}

// last is the email of the last saved signup.
type last struct {
	Email string
}

func newProfile(email string, age int) profile {
	return profile{
		Email: form.NewField(email),
		Age:   form.NewField(age),
		Agree: form.NewField(true),
	}
}

func newLast(email string) last { return last{Email: email} }

// Validate checks each used input.
func (p *profile) Validate(lv live.Ctx) {
	if p.Email.Used() && !strings.Contains(p.Email.Get(), "@") {
		p.Email.AddError("must contain @")
	}
	if p.Age.Used() && !p.Age.Malformed() {
		switch age, ok := p.Age.Value(); {
		case !ok:
			p.Age.AddError("is required")
		case age < 18:
			p.Age.AddError("must be 18 or older")
		}
	}
	if p.Agree.Used() && !p.Agree.Get() {
		p.Agree.AddError("must be accepted")
	}
}

// Save stores a valid signup and starts a new form.
func (s *signup) Save(lv live.Ctx) {
	s.Profile.Email.Set(strings.TrimSpace(s.Profile.Email.Get()))
	s.Profile.Validate(lv)
	if form.HasErrors(&s.Profile) {
		return
	}
	s.Last = newLast(s.Profile.Email.Get())
	s.Profile = profile{}
}

// Clear starts a new form.
func (s *signup) Clear(lv live.Ctx) { s.Profile = profile{} }

// Forget drops the last signup.
func (l *last) Forget(lv live.Ctx) { *l = last{} }

// mountSignup starts with an empty form.
func mountSignup(lv live.Ctx) (*signup, error) { return &signup{}, nil }

// mountEdit starts with a stored user's values in the form.
func mountEdit(lv live.Ctx) (*signup, error) {
	u, err := users.Find(lv, lv.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return &signup{Profile: newProfile(u.Email, u.Age)}, nil
}
```

`users` stands for the application's store.

### The Field API

- `form.NewField(v)`: a field that holds a value, for a mount.
- `Get() T` and `Value() (T, bool)`: the value, and whether the field holds one.
- `Text()`, `Error()`, `Used()`, `Malformed()`: the input's editing state.
- `Set(v)` and `AddError(msg)`: changes from a handler. `Set` rewrites the text
  too.
- `form.HasErrors(&form)`: whether any field has a validation error.

### What livegen writes around a handler

```go
"signup:Save": func(lv live.Ctx, e live.Event) error {
	if err := form.Decode(&s.Profile, e); err != nil {
		return err
	}
	s.Save(lv)
	return nil
},
```

### Trade-offs

For:

- No encode step and no changed-field rule: `Set` keeps a field's value and text
  consistent.
- A new form renders empty inputs and a loaded 0 renders "0", without pointer
  fields.
- Templates and handlers reach a field's validation error through the field, not
  through a string key. Only the tag names the input.
- The `value` and `checked?` rewrites do not depend on the `for` attribute, and
  the explicit calls work with stock templ.

Against:

- Every read goes through `Get()` or `Value()`. Code outside the form, such as a
  store, takes the plain values, so a handler converts the form before a save.
- Form-level questions, like `HasErrors`, need reflection over the fields.
- A zero `Field` and `NewField` of a zero value render differently, which is one
  more concept for a reader.

### Open questions

- Whether `Set` clears the field's malformed flag and its validation error.
- Whether `HasErrors` uses reflection or a method that livegen generates for
  each form.

## Stage 1: the form package API

The names the book, the fixture and the specs share. A form struct embeds
`form.Form` and tags one field per input.

Building a form from a value:

- `form.New[T any](v T) T` fills the embedded `Form`'s texts from the tagged
  fields, so a mount writes `form.New(profile{...})`. A zero struct stays empty.

Reading, mostly from a template:

- `Text(name) string` is the input's text.
- `Checked(name) bool` is a checkbox's state.
- `Error(name) string` is the input's validation error, empty without one.
- `HasErrors() bool` reports whether any input has a validation error.
- `Used(name) bool` reports whether the client counts the input as used.
- `Malformed(name) bool` reports whether the text failed to parse.
- `Blank(name) bool` reports whether the client sent the input empty.
- `Parsed() bool` reports whether every field parsed.

Writing, from a handler or a rule:

- `AddError(name, msg string)` records a validation error.

The steps a generated entry takes, as package functions over the form struct:

- `Decode(f *T, src Source) error` records the texts, the markers and the
  values, sets nil or the zero value for an empty input, and records a parse
  error for a malformed one.
- `Validate(f *T) error` calls the struct's own `Validate()` when it has one.
  Stage 2 adds the tag rules ahead of that call.
- `Update(f *T, fn func()) error` runs the handler, then writes the texts of the
  fields it changed and drops the validation errors those fields had before the
  call. An error the handler adds during the call stays.

`Update` keeps the before-and-after pair in one place, so the snapshot and the
encode are unexported.

Every function takes the form struct through a constraint, so a struct without
the embedded `Form` fails to compile:

```go
// Struct is a struct that embeds Form.
type Struct interface{ isForm() }

func (Form) isForm() {}
```

Out of stage 1: the `validate` tags, the syntax sugar, and lists rendered by a
loop.
