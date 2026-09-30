# Serve your first page

**What will you build?**

Build a page that shows “Count: 0”.

## Create the project

**How do you set up a livetempl project?**

Start with a new Go module. Install livetempl and add its generator, livegen, as a project tool. You will use livegen after changing a template, then run the application with `go run .`.

**What are the parts of a live page?**

A live page has three parts: a Go value containing its state, a function that creates that value, and a template that displays it. Begin with the value and its initial count; the buttons can come later.

Run in your terminal:

```bash
mkdir counter && cd counter
go mod init example.com/counter
go get github.com/bilus/live-templ
go get -tool github.com/bilus/live-templ/cmd/livegen
```

**What do the setup commands create?**

Go creates `go.mod` for `example.com/counter` and records the dependencies and tool.

## Start the count at zero

**How does the counter get its initial value?**

Create `counter.go`. The `counter` value is the page state, and `mountCounter` creates it. Returning an empty struct gives `Count` its Go zero value.

**When is page state created, and which tab owns it?**

Each connected browser tab has its own page state on the server. Opening the same address in another tab creates a separate counter. The mount function runs for the initial page request and again when the page establishes its live connection. A reload repeats both steps with fresh state, so this counter starts at zero again.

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
```

## Describe the heading

**How do you display a Go value in HTML?**

Create `counter.templ`. templ is a Go templating language: a `templ` declaration looks like a function with HTML in its body. Put a Go expression inside braces to display its value. Here, `{ c.Count }` supplies the number after “Count:”.

**What parameters does a live page template receive?**

The first parameter of a live page template is always `live.Ctx`, named `lv` by convention. The second is the page state. Together, the template and state describe the heading the browser should display.

`counter.templ`:

```go
package main

import "github.com/bilus/live-templ/live"

templ counterPage(lv live.Ctx, c *counter) {
	<h1>Count: { c.Count }</h1>
}
```

## Register the page

**How do you register the template and mount function as an HTTP page?**

Create `main.go`. livegen supplies `counterPageComponent` from the template named `counterPage`; use that function when registering the page. `app.Handler` returns both the HTTP pattern and its handler, so you can pass the result directly to `mux.Handle`.

**What else must you register to make the page live?**

Register the assets and socket alongside the page. The app supplies the surrounding HTML document and scripts. Your template only needs the page content, while the socket lets the page respond to events once its live connection is established.

`main.go`:

```go
package main

import (
	"log"
	"net/http"

	"github.com/bilus/live-templ/live"
)

func main() {
	app := live.NewApp()
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/", counterPageComponent, mountCounter))
	mux.Handle(app.Assets())
	mux.Handle(app.Socket())
	log.Println("listening on http://localhost:4000")
	log.Fatal(http.ListenAndServe("localhost:4000", mux))
}
```

## Open the page

**How do you generate and run the application?**

Generate the Go code, resolve its dependencies and start the server. Run these commands from the `counter` directory. livegen reads the templates under the current directory; run it again whenever you change a template. The first generation also needs `go mod tidy`.

Run in your terminal:

```bash
go tool livegen
go mod tidy
go run .
```

**How can you tell that the server has started?**

The server logs `listening on http://localhost:4000` and keeps running.

**What should you see when you open the page?**

Open <http://localhost:4000>. You should see “Count: 0”. The browser receives readable HTML on its initial request. The page then establishes its live connection, ready for the buttons you will add next.

> <span style="color:red">**NEW CODE**</span>
>
> **Under the hood**
>
> **What does livegen write?**
>
> Two files next to `counter.templ`. `counter_templ.go` renders the HTML for the first request. `counter_live.go` holds the live parts: a tree function, which renders the template as statics and slots, and the component function that `app.Handler` takes. The statics are the markup that never changes; a slot is the value of one expression.
>
> ```go
> func counterPageTree(lv live.Ctx, c *counter) (*tree.Tree, error) {
> 	t_g1 := tree.New([]string{"<h1>Count: ", "</h1>"})
> 	t_g1.Set(0, tree.Text(c.Count))
> 	return t_g1, nil
> }
> ```
>
> **What crosses the wire?**
>
> The first request gets the HTML document, with the page rendered inside it and the two client scripts. The browser runs Phoenix LiveView's JavaScript client, which opens the socket and joins the page. The join's reply carries the tree: the statics under `"s"`, and each slot's value under its index.
>
> ```json
> {"0":"0","s":["<h1>Count: ","</h1>"]}
> ```

## Review

**What should you take from this chapter?**

- A page combines state, a mount function and a template.
- The template describes the page from the current state.
- Each connected tab has its own state; a reload creates fresh state.
- Register the page, assets and socket to serve a live application.

**What will you add next?**

Next, [change the count with a click](02-events.md).
