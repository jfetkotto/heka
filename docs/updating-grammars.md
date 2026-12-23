# Updating grammars, queries and languages

heka needs no other editor for any of this. What it uses is in this repository, and
the only things fetched are grammars, from the projects that make them.

| What | Where | Changed |
|---|---|---|
| Languages: names of files, comments, quotes, indentation | `internal/syntax/languages.toml` | by hand |
| The nine languages that heka treats specially | `internal/syntax/language.go` | by hand |
| Queries: highlights, injections, text objects, folds | `internal/syntax/queries/` | by hand |
| Grammars that heka converts: repository, commit, licence | `internal/syntax/sources.toml` | by hand and by `./import` |
| Their scanners, ported from C | `internal/syntax/scanners/` | by hand |
| All other grammars | gotreesitter, at the version in `go.mod` | with `go get` |
| `imported.go`, `converted/`, `licenses/`, `testdata/samples.txt` | `internal/syntax/` | only by `./import` |

`licenses/GRAMMARS.txt` lists the repository and commit of every grammar, also of
those in gotreesitter.

The queries began as copies of those of Helix and Mitos. Many were written there, so
they have no other source, and those that come with a grammar often use other names
for things. They are heka's to maintain now. Each file says where it is from, which
has to stay, as does the licence in `queries/LICENSE`.

Long comments and long lists have to be quick too, so these are written in another way
than elsewhere:

- `(comment)`, and never `(comment)+`, which compares each comment with all those
  before it. heka finds the others in the same run.
- `(#set! before "function class")` in place of `(comment)+ . (function)`, for comments
  that are the documentation of what comes after the run.
- `((_) @entry.around (#has-parent? @entry.around array))` in place of
  `(array (_) @entry.around)`, which goes through all of the list for one entry.

## Commands

Run these in `internal/syntax`. `DIR` is any directory to keep the sources of
grammars in. An empty one will do.

```
go run ./import DIR                     make everything again, after a change
go run ./import DIR update              first take the newest commit of each grammar
go run ./import DIR update latex vim    the same for some
go run ./import DIR accept latex vim    say that what it found in these is all right
```

It converts nothing while there is something that a person has to look at:

- **The licence files have changed.** Read them. If the licence is another one,
  change `licence` in `sources.toml`. GPL, AGPL and LGPL grammars and those without a
  clear licence cannot be in heka.
- **The scanner has changed.** Make the same change in `scanners/`. The command that
  is printed shows the difference.
- **More of its tests fail.** Most often the scanner, or the tests are out of date.
- **A query does not fit.** The grammar has new names for things. Change the query.
  This one cannot be accepted.
- **There is no `src/parser.c`.** Some projects stopped keeping it. Put the old `rev`
  back.

To put back the old commits, use the `checked` ones, or `git checkout sources.toml`.

## gotreesitter

`go get github.com/odvcencio/gotreesitter@VERSION`, then `go run ./import DIR`, which
finds the queries that do not fit any more.

## Adding a language

1. If gotreesitter has no grammar for it, add `git`, `rev` and `licence` to
   `sources.toml`, after reading the licence.
2. Add it to `languages.toml`, and its queries to `queries/NAME/`.
3. If the grammar has a scanner, port it to `scanners/`.
4. If the grammar has no tests, add a few lines to `import/samples.txt`.
5. Run `./import`, and then with `accept NAME`.

Then run the tests of `internal/syntax`, and the checks in `AGENTS.md`.

## Left out

| Why | Grammars |
|---|---|
| GPL, AGPL or LGPL | blueprint, drools, gas, hare, jinja2, nginx, prolog, vala, wren, and caddy, disassembly and jq of gotreesitter |
| No clear licence | adl, lpf, supercollider |
| No source known | bovex, cabal, idris, llvm-mir-yaml, mint, qmv |

For hare, jinja, nginx and prolog heka has the grammars of gotreesitter, which are
other ones.
