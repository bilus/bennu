# Send a value with an event

**What will you add to the counter?**

Add Reset and 100 buttons that share a handler.

## Accept the count as a parameter

**How can two buttons share a handler?**

Replace `counter.go` with the file below. The new `Set` method takes an integer after `lv` and assigns it to `Count`. Resetting the counter and setting it to a hundred are the same operation with different inputs, so they can use the same method.

**How does setting the count differ from incrementing it?**

Keep `Inc` and `Dec` for relative changes. A click on plus adds to the current value; a click bound to `Set` chooses the new value directly. The template will supply the input that distinguishes the two new buttons.

`counter.go`:

```go
package main

import "github.com/bilus/live-templ/live"

// counter is the page state.
type counter struct {
	Count int
}

// mountCounter starts each tab at zero.
func mountCounter(lv live.Ctx) (*counter, error) {
	return &counter{}, nil
}

func (c *counter) Inc(lv live.Ctx) { c.Count++ }

func (c *counter) Dec(lv live.Ctx) { c.Count-- }

// Set replaces the count.
func (c *counter) Set(lv live.Ctx, n int) { c.Count = n }
```

## Give each button its value

**How does each button supply its argument?**

Replace `counter.templ` with the file below. Reset binds zero to `n`; the 100 button binds a hundred. Arguments after `lv` match the handler parameters by position, just as they do in an ordinary Go call.

**When does a bound argument change the count?**

Both bindings still wait for a click. The initial page shows zero because `mountCounter` starts the count there, not because rendering the Reset button calls `Set`. When you click 100, the server calls `Set` with that value and renders the heading from the new state.

`counter.templ`:

```go
package main

import "github.com/bilus/live-templ/live"

templ counterPage(lv live.Ctx, c *counter) {
	<h1>Count: { c.Count }</h1>
	<button phx-click={ c.Dec(lv) }>-</button>
	<button phx-click={ c.Inc(lv) }>+</button>
	<button phx-click={ c.Set(lv, 0) }>Reset</button>
	<button phx-click={ c.Set(lv, 100) }>100</button>
}
```

## Check an argument before running

**How can you check an argument before running the application?**

livegen checks a literal argument against the handler's parameter type. To try that check, temporarily replace `100` with `"ten"` in the last button and run `go tool livegen`. Generation stops with an error identifying the button and the integer parameter. Restore `100` before continuing.

**Which parameter types can handlers accept?**

The method signature therefore constrains what each binding can supply. `Set` accepts an integer, so its buttons need integer arguments. You can also use `string`, `int64`, `float64` and `bool` parameters for other handlers when the application needs those values.

> **Under the hood**
>
> **How does the argument reach the handler?**
>
> The argument becomes an HTML attribute named after the handler parameter: `phx-value-n="100"`. The generated handler reads that value as an integer before calling `Set`. For the invalid `"ten"` argument, livegen reports `<button phx-value-n="ten">: Set wants int`. The parameter name in that message connects the button's value to `n` in your method.

## Combine the actions

**How do you run the updated counter?**

Keep `main.go` unchanged. Stop the running server with Ctrl-C, generate again and restart it.

Run in your terminal:

```bash
go tool livegen
go run .
```

**How can you tell that the server has restarted?**

The server logs `listening on http://localhost:4000`.

**What happens when you combine setting and incrementing the count?**

Reload <http://localhost:4000>, click 100 and then plus: the count becomes 101. Click Reset and then minus: it becomes -1. Each handler changes the same counter, and the heading follows its current value.

## Review

**What should you take from this chapter?**

- Arguments let several controls use the same handler with different inputs.
- Arguments after `lv` match the handler's parameters by position.
- livegen checks literal arguments against the parameter types.
- Handlers compose through shared page state: setting the count changes the starting point for the next increment.

**What will you build next?**

Next, [display a todo list](04-todomvc-page.md).
