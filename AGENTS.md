# Agent instructions

These rules apply to every coding agent and contributor working in this
repository.

## Branches

Never commit directly to `main` or `devel`. Every change goes
**branch -> devel -> main**:

1. Cut a branch from `devel`, named for the kind of change:
   `feature/<slug>`, `bugfix/<slug>`, `perf/<slug>`, `ci/<slug>`,
   `chore/<slug>`. One change per branch.
2. When it is ready (see "Before merging"), merge it into `devel` with a
   merge commit: `git merge --no-ff <branch>`.
3. `main` holds released code only. At a release, `devel` is merged into
   `main` and the merge is tagged `vX.Y.Z`; the tag triggers the release
   workflow, which runs what CI runs and then goreleaser.

## Git commits

Never add a `Co-Authored-By: Claude ...` trailer (or any other
AI-attribution line, such as "Generated with ...") to commit messages or
pull request descriptions. End the commit message after its last content
line.

## Commit messages

Keep commit messages short: a concise, accurate subject line plus at most
1-3 sentences in the body stating what changed. Do not include root-cause
narratives, symptom walkthroughs, or alternatives-considered discussion.

## Writing style

Never use the em-dash character in any output: prose, docs, commit messages,
code comments, all of it. Use a comma, colon, parentheses, or split into two
sentences instead.

Use UK English spelling everywhere: docs, comments, commit messages and
user-facing text (colour, organisation, licence, centre, behaviour, -ise).
Identifiers from other packages (`color.Color`) and the `LICENSE` file
keep their own spelling.

Doc comments explain why, not just what.

## Design rules

`docs/roadmap.md` holds the scope, the architecture decisions and the order
of work.

- Positions are byte offsets into a `text.Rope`. Convert to graphemes,
  display columns or UTF-16 only where a user, a screen or a language server
  needs them.
- Every change to a document is a transaction (`internal/edit`).
- One goroutine owns editor state. Workers get immutable snapshots and send
  back messages tagged with the document and version they are about.
- Only `internal/term` imports ultraviolet, only `internal/syntax` imports
  gotreesitter. Nothing imports svparse: heka treats sigils as it does any
  other language server.
- Commands are named entries in one registry. Keys, the `:` prompt, the
  palette, macros and dot repeat all go through it.

## Before merging

Run what CI runs (`.github/workflows/ci.yml`):

```sh
go build ./... && go vet ./... && go mod tidy -diff && go test ./... -race && test -z "$(gofmt -l .)"
go test ./... -run '^$' -bench . -benchtime=1x
GOTOOLCHAIN=go1.26.0 go run honnef.co/go/tools/cmd/staticcheck@2026.2.1 ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.8.0 ./...
```

staticcheck 2026.2.1 cannot read packages built by a newer Go toolchain,
hence the `GOTOOLCHAIN` pin. CI runs the newest Go 1.26 patch release
(`go-version: "1.26.x"`), so govulncheck there sees the standard library's
security fixes; `go.mod`'s `go 1.26.0` is only the oldest Go that builds
heka.
