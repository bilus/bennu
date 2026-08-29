# The planning process

This replaces the twin format described in `AGENTS.md` under "Plans: the entry
in todo.org, the layer in the book". Where the two disagree, this file wins
until that section is rewritten.

Everything else in `AGENTS.md` still holds, including the rule that an open
design question gets settled in chat before any of this is written.

## What a plan looks like

A stage under review shows each change once, in the block that tangles, with a
badge above it and a generated diff below it. There are no twin blocks, and the
old version is never rendered.

```org
*************** PLANNED [A] why this changes :stage2:
One or two sentences: what changes here, and what forced it.
*************** END

#+name: thing
#+begin_src go :tangle live/thing.go
... the new code, which tangles ...
#+end_src

#+name: thing--was
#+begin_src go :tangle no :exports none
... the code as it stood ...
#+end_src

#+begin: src-block-diff :old thing--was :new thing
#+end:
```

The `--was` block is invisible in the PDF, because pandoc drops `:exports none`
before any filter runs. `src-block-diff` still reads it, because that writer
runs in Emacs over the org buffer rather than through pandoc.

An addition has nothing to diff against, so it needs no `--was` block and no
dynamic block. Say so in the badge.

Prose changes go inline, as CriticMarkup: `{~~old~>new~~}`, `{++new++}`,
`{--old--}`. Never write a before-and-after pair of paragraphs.

Letters run A, B, C in document order across the whole stage, and every badge
carries the stage tag.

## Badge placement

Put the badge before the paragraph, never between a paragraph and its block.

lit says this already. Under this format, breaking it edits shipped source: the
paragraph directly above a `:comments org` block becomes that block's doc
comment, and a badge in that position tangles as `// END`. That is measured, not
inferred. Nothing else catches it, because the file still compiles and the tests
still pass.

## Two modes

The new code tangles either way, so the compiler checks every changed signature
before a human reads one. That is the point of the format: nothing compiles a
twin.

- **No holes.** The change is complete, so the tree tangles green and the stage
  arrives as one commit. Review happens on finished work.
- **Holes.** The skeleton tangles and compiles, and tests may be red wherever a
  test reaches a hole. The census names those holes, so any other failure is a
  real one. Review happens before the fill.

Holes are a sizing decision, not a default. A stage without them has no
reviewable middle, so stage size is the only lever on review size. Prefer small
stages.

## Working a stage

1. Settle the design in chat. Take a position, name the rejected alternative.
2. Write the stage entry in `todo.org`, tagged `:stageN:`.
3. Write the layer in the book: badges, after-blocks, `--was` blocks, dynamic
   blocks, CriticMarkup.
4. `make tangle`, then refresh the dynamic blocks per chapter. `make tangle`
   only refreshes them in `BOOK.org`, so a chapter reached through `#+INCLUDE`
   needs its own pass.
5. Verify: `go build ./...`, `go test -count=1 ./...`, the Playwright specs,
   and `make check` with no content diff.
6. `make review`, put `book.pdf` in front of the maintainer, and stop.
7. Commits are the maintainer's. Never commit or push.

## Acceptance

On approval, consolidation removes markup and nothing else:

- every badge, from the `PLANNED` line through its `END` line
- every `--was` block
- every `src-block-diff` dynamic block
- CriticMarkup, keeping the green half and dropping the red

Then retangle and mark the stage `DONE`.

**Acceptance must not change any generated file.** Hash the generated tree
before consolidating and again after, and compare. This is the check that caught
the misplaced badge described above, and it is the only thing that would have.

```bash
find live component tree channel e2e examples -type f \( -name '*.go' -o -name '*.templ' -o -name '*.js' \) ! -name '*_templ.go' -print0 | sort -z | xargs -0 md5 -q | md5 -q
```

If the hash moves, something in the plan layer was tangling that should not have
been, or a badge stole a doc comment. Find it before accepting.

## Accepted differences

CriticMarkup inside a doc-comment paragraph tangles verbatim, braces and all,
into the generated source. That is accepted: the line is a comment, so it
compiles, `make check` stays clean because the book and the tree agree, and
acceptance removes it. The alternative was a tangler change in babble, which is
not worth its complexity.

Never put CriticMarkup inside a code block body. That would not compile.

## Markers

Three markers, three meanings. The source always says which is which, and the
colours separate them in the PDF.

| marker | colour | means |
|---|---|---|
| `{{{missing(...)}}}` | red | this behaviour is absent |
| `{{{revise(...)}}}` | purple | this prose needs rework |
| `{--...--}` | red, struck through | acceptance deletes this |

Org macro arguments split on commas, so every comma inside `missing` or
`revise` has to be escaped as `\,`. Unescaped, pandoc emits only the words
before the first comma and reports nothing. That matters far more over a
paragraph than over the short strings the trap was first written for.

## Stage entries in todo.org

One entry per stage, tagged `:stageN:`. The body records why one approach beat
the obvious one, which is the thing git does not hold. Keep an ordinary entry
under thirty words.

## Known gaps

The census misses the hidden blocks. lit greps for `--planned`, and this format
uses `--was`, so a plan sweep will not find them. Grep the stage tag instead.

`plan-toc` indexes one buffer, and the chapters reach the book through
`#+INCLUDE`, so a generated jump list finds nothing. Grep the stage tag.

When the delta is the whole block, the diff below repeats the block above line
for line. Nothing suppresses that yet.
