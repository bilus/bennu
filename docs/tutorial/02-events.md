# Change the count with a click

**What will you add to the counter?**

Add buttons that increment and decrement the count.

## Give the counter two actions

**How do you define actions that change the count?**

Replace `counter.go` with the file below. `Inc` and `Dec` are ordinary methods on the page state. Each receives `lv` first and changes `Count` on its receiver. The mount function stays the same: it supplies the initial state, while these methods change the state after the page opens.

**What updates the heading after the count changes?**

You do not write a second method to refresh the heading. After an event handler runs, the server renders the page using the updated state. The template already says where `Count` appears.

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
```

## Bind each button to an action

**How do you connect each button to its handler?**

Replace `counter.templ` with the file below. Put the method call in `phx-click`, passing `lv` as its first argument. The minus button selects `Dec`; the plus button selects `Inc`.

**Does rendering the button call its handler?**

Although `c.Inc(lv)` looks like a Go call, inside this event attribute it binds an action to a future click. Rendering the button does not increment the count. When you click it, the server runs `Inc` on this tab's counter and renders the updated page. The same rule applies to `Dec`, which subtracts from the current value.

`counter.templ`:

```go
package main

import "github.com/bilus/live-templ/live"

templ counterPage(lv live.Ctx, c *counter) {
	<h1>Count: { c.Count }</h1>
	<button phx-click={ c.Dec(lv) }>-</button>
	<button phx-click={ c.Inc(lv) }>+</button>
}
```

> **Under the hood**
>
> **How does the event binding identify the handler?**
>
> livegen translates the click binding into `live.On(lv, c.Inc)`. This produces the event name `counter:Inc`. The generated dispatch table associates that name with the call to `c.Inc(lv)`.
>
> **How does the changed count reach the displayed page?**
>
> After the handler changes the count, the server compares the new rendering with the previous rendering and sends a diff. The client applies that change to the page. That is how changing `Count` updates the heading without your handler manipulating HTML.

## Try both buttons and a second tab

**How do you run the updated application?**

Stop the running server with Ctrl-C, regenerate and restart it.

Run in your terminal:

```bash
go tool livegen
go run .
```

**How can you tell that the server has restarted?**

The server logs `listening on http://localhost:4000`.

**What happens when you try both buttons?**

Reload <http://localhost:4000>, click plus twice, then minus once. The heading changes from zero to two, then to one. You can keep subtracting; the handler places no lower bound on `Count`.

**Do tabs share a count, and does a reload preserve it?**

Open the address in another tab. Its count starts at zero, while the first tab retains its own count. Now reload the first tab: it also returns to zero. Handler changes belong to that connected page state; `mountCounter` still creates a fresh value on each reload.

## Review

**What should you take from this chapter?**

- An event binding selects a handler to run when the event happens.
- The handler changes the page state on the server.
- Rendering uses that changed state to update the page.
- Changes in one tab do not change another tab's counter.

**What will you add next?**

Next, [send a value with an event](03-event-values.md).
