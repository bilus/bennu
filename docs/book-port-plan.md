# Porting the layered book into master: done

Source: `.claude/worktrees/implementation-layers`. This file is not committed.

## Commits

| Commit | Content |
|---|---|
| `a7a524b` | Values and encodings: TREE, WIRE, TOKENS, READ, FORMS, the first part of ASSEMBLY, `H:5` in `BOOK.org` |
| `c90b17a` | Page evaluation and execution: STATE, PROCESSES. The `WELCOME.org` link to the `Ctx` description returned here. |
| `addff5b` | Serving live pages: APPLICATION, DYNAMICS, PAGE_ADAPTER, SESSION, DEAD_RENDER, JOIN |
| `86c3e11` | Putting the layers together: EXAMPLES, and the two `<<counter-template-body>>` listings of `GENERATION.org` |
| `7aaa120` | How the parts work together: OVERVIEW, the two diagrams, `BIG_PICTURE.org` deleted |
| `305184f` | Index pages: `BOOK.org`, `IMPLEMENTATION.org`, `GENERATION_PART.org` |

After each commit: the tangled sources were byte-identical, `go vet` and
`go test ./...` passed, `make check` reported only `examples/_signup`, no link
dangled, no id or block name appeared twice, and `make weave` built the PDF.

`book/` and `BOOK.org` now equal the worktree's.

## Left to decide

- `docs/book-port-log-todo.patch`: the worktree's `LOG.org` entries for
  2026-09-18 and its two DONE entries in `todo.org`. It applies cleanly.
- The new chapters have not had a prose review. `tools/prose-check.py` reports
  hits in every one, most in EXAMPLES, JOIN, FORMS and DYNAMICS.
- `flow.svg` keeps its old labels (`GET /crew`, `click "inc"`, `{"0": "4"}`).

## Content restored in the worktree before porting

- TOKENS: the `Phoenix.Token` aside.
- JOIN: the `Map.merge` aside and the form event frame.
- PROCESSES: the `missing` note on the two implementations.
- DEAD_RENDER: the `missing` note on the page title.
- EXAMPLES: the `XXX:` note on the validation example.
- OVERVIEW: `fig:flow` in the opening.
- 103 paragraphs that repeated a block's doc comment were removed.

Not restored, because the new text states the point or drops the claim: both
`revise` notes, the `missing` notes on the secret, the unencrypted map, the
generator's usage and the generated component, and the `http.StripPrefix`
quote, which `app.Assets()` made obsolete.
