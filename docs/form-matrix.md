# Form test matrix

The cases the form syntax has to cover, and the level each one belongs to.
`docs/tutorial` is the baseline for the syntax. `examples/_signup` sketches it
for more field types: `signup.templ` and `signup.go` for a single form,
`tasks.templ` and `tasks.go` for a list of forms.

Four levels:

- `form`: a Go test in the `form` package, over a decode, the rules and the
  encode.
- `transform`: a test case of a transform's table-driven test.
- `generator`: a test case of a livegen table-driven test, over the generated
  entry or the tree.
- `spec`: a Playwright spec against a fixture page.

## Field states after a decode

| Case | Expected | Level |
|---|---|---|
| a required text, empty | "is required" | form |
| a required text, present | the value, no error | form |
| a text below its minimum length | the tag's error | form |
| a required int, empty | "is required", not a parse error | form |
| a required int, "abab" | "must be a whole number", no rule errors | form |
| an int that allows 0, "0" | the value 0, no error | form |
| an int that allows 0, empty | "is required" | form |
| an optional pointer, empty | nil, no error | form |
| an optional pointer, present | the value | form |
| an untouched input on a change | no error, and the field keeps its value | form |
| an emptied input on a change | "is required" | form, spec |
| an unchecked box | false, and the acceptance rule's error | form, spec |
| a checked box | true | form, spec |
| an input missing from the event | the field and its text stay as they were | form |

## Validation

| Case | Expected | Level |
|---|---|---|
| a tag rule, such as `email` | the tag's error under that input | form |
| a custom rule in `Validate` | its error under that input | form |
| a custom rule on a malformed field | dropped, and the parse error stays | form |
| a rule reading two fields | runs only when both parsed | form |
| an error a handler adds | survives the encode | form |
| an old error of a field a handler changed | dropped by the encode | form |
| `required` on a checkbox | no error, since the box always arrives | form |
| a second decode | the errors describe the new values | form, spec |

## Render and encode

| Case | Expected | Level |
|---|---|---|
| a mount using `form.New` | every input shows its value, 0 included | form, spec |
| a mount without `form.New` | every input empty | form, spec |
| a handler changing a field | that input shows the new text | form, spec |
| a handler replacing the form | the inputs and the errors clear | form, spec |
| a handler changing one field | another input keeps its malformed text | form |
| a malformed text | stays in its input until the next event | spec |
| a handler validating after its change | the fresh error shows | spec |
| the tree and templ's render | identical markup for empty and filled forms | generator |

## Bindings and events

| Case | Expected | Level |
|---|---|---|
| a call binding with `lv` alone | `live.On`, and no `phx-value` | generator |
| a call binding with a parameter | `live.On` plus `phx-value-<param>` | generator |
| a parameter of the wrong type | a compile error through `live.Arg` | generator |
| a form with `for` and no `phx-change` | the attribute and an `id` are inserted | transform |
| the inserted change entry | decodes, keeps the errors, skips the rules | form, spec |
| a submit with a malformed field | the handler still runs | spec |
| a method of the form struct, bound on its form | `New/todoForm:Changed`: the field, then the type | generator |
| a page method bound on a form | `New/todos:Add`: the form's field, then the page's type | generator |
| one method on a form and on an input | two entries, and only the form's entry decodes | generator |
| a blur on an input inside a form | the handler runs without a decode | generator, spec |
| two forms of one type on a page | separate state and separate event names | generator, spec |

## Lists of forms

| Case | Expected | Level |
|---|---|---|
| a row with a root `id` | its events reach that row | generator, spec |
| a form in a row | `todo-3/Edit/todo:Save`: the row, the field, the type | generator, spec |
| typing in one row | other rows keep their texts and errors | spec |
| an append | every row keeps its own state | spec |
| a delete | the removed row's state goes with it | spec |
| a reorder | routing and state follow the rows | spec |
| a handler on the row | decodes into that row's form | generator |
| a page handler with `phx-value-id` | decodes into the row named by the id | generator, spec |
| a page form and a row form of one type | separate state | spec |

## Client conformance

| Case | Expected | Level |
|---|---|---|
| a reconnect | the client replays the typed text into the form | spec |
| a change event | untouched inputs come with `_unused_` markers | form, spec |
| a submit event | every input counts as used | form, spec |
| a checkbox | the transform writes the hidden input before it | transform |
| a repeated key | the decoder keeps the last value | form |
| `phx-debounce="blur"` on an input | one change event per blur | spec |

## Generation

| Case | Expected | Level |
|---|---|---|
| `value={ s.Profile.Age }` | `s.Profile.Text("age")` | generator |
| `checked?={ s.Profile.Agree }` | `s.Profile.Checked("agree")` | generator |
| `for={ s.Profile }` | `live.For(lv, s.Profile)` | generator |
| `@counterPage(lv, &s.Left)` | the instance gets the id `Left`, its field | generator |
| `for` naming a field that is not a form | a generation error | generator |
| a handler on a field that is not a form | a generation error | generator |
| a loop row without a root `id` | a generation error | generator |
| `value=` on a field without a `form` tag | a generation error | generator |
