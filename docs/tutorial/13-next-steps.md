# Extend the application

**What can you build on the completed application?**

You have a page whose events change server-side state and whose template describes the result; three more features let you organize a larger application.

## Choose the next feature

**Which features help organize a larger application?**

- A nested template can render part of a page with its own state, using a call such as `@counterPage(lv, &s.Left)`. The instance takes its identity from its field, `Left`, as a form does.
- A route such as `app.Handler("/lists/{list}", ...)` makes its parameter available to the mount through `lv.PathValue("list")`, so the requested path can select a list.
- `live.WithSession(read)`, passed to `app.Handler` after the mount, reads request session data such as a cookie; mounts and handlers retrieve values with `lv.Session("user")`.

## Run the finished application

**How do you run the finished application?**

From the TodoMVC project directory, stop any previous server and run:

```bash
go tool livegen
go run .
```

**Which behaviors can you try in the finished application?**

Open [localhost:4000](http://localhost:4000). Add a todo, edit its title, complete it, and switch filters. Your handlers change state, and the page shows the result. Reloading loads the stored records for a fresh page while the server stays running.

## Review

**What should you take from this chapter?**

- Nested templates can divide a page into parts with their own state and identity.
- Route parameters make the requested path available during mounting.
- Session values make request data available to mounts and handlers.

**Where can you revisit a tutorial feature?**

Return to the [tutorial index](README.md) to revisit the feature you want to extend.
