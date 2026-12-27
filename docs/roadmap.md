# heka: roadmap to daily driver and beyond

## Context

`heka` is a new selection-first modal terminal editor in Go, inspired by Helix and Mitos but carrying only the features chosen below. This document sets the architecture and the order of work.

**Daily driver means:** SystemVerilog through `sigils`, Go through `gopls`, basic git integration, and working over ssh inside old tmux (2.7 on RHEL 8).

### Scope

| In, by daily driver | In, after | Out |
|---|---|---|
| Motions, multiple selections, regex select/split, registers, undo, search, `:` commands | File explorer | DAP |
| Syntax-node expand/shrink, textobjects, surround, auto-pairs | Quicklist, project replace | Plugins and scripting |
| Macros, dot repeat, snippets | Git review UI | Client/server |
| Splits, file/buffer/grep/undo tree pickers, key hints, command palette | Saved sessions | Embedded RTL hierarchy |
| Bufferline, indent guides, rulers, gutters, statusline | | Spell check, image preview, jj, Windows |

No early seams are built for the "Out" column.

## Decisions

1. **No Bubble Tea: use `ultraviolet` directly.** It is the layer beneath Bubble Tea v2 and already provides input events, raw mode, alt screen, resize, mouse, paste, kitty keys, cursor shapes and a diffing renderer. Bubble Tea would add an Elm loop heka does not need, and a cells to string to cells round trip on every frame. Rune writes its own event loop, frame pacing, suspend/resume, panic recovery and clipboard.
2. **Ultraviolet stays inside `internal/term`.** It has no tagged releases, so pin a commit and upgrade deliberately. Everything else sees heka's own event, cell and style types. Views paint straight into the cell grid, with no lipgloss. If ultraviolet proves unsuitable, `tcell` v3 is the fallback and only this package changes.
3. **Persistent rope, byte offsets everywhere.** Immutable, so workers take snapshots without locks. Nodes carry byte, newline and UTF-16 counts. Convert to grapheme, display column or UTF-16 only at the edges. sigils does not negotiate an encoding, so UTF-16 is required.
4. **All edits are transactions**: a `ChangeSet` (retain/delete/insert) plus the resulting selection. Undo, LSP sync, tree-sitter edits, diagnostics and snippet tabstops all map through it.
5. **Tree-sitter through gotreesitter for every language**, hidden behind `internal/syntax`. Pin the version (currently v1.0.0-rc.2) and import grammars one package at a time, so the GPL ones in its default catalogue (`caddy`, `disassembly`, `jq`) are never linked. Where it has no grammar for a language, or one that the queries do not fit, `internal/syntax/import` converts the one that `internal/syntax/sources.toml` names into `internal/syntax/converted`, and runs the tests that come with it. The scanners of those are ported by hand in `internal/syntax/scanners`. Converted grammars are parsed afresh after each edit. GPL, AGPL and LGPL grammars and those without a clear licence are left out, as [updating-grammars.md](updating-grammars.md) lists. The list of languages and the queries are heka's own, and no other editor is needed to update any of it. All of it is in the binary, and each language is only loaded when first used. SystemVerilog does not use the bundled `verilog` grammar, which fails on real code, but [tree-sitter-systemverilog](https://github.com/gmlarumbe/tree-sitter-systemverilog) (MIT), converted like the others. heka does not depend on svparse: SystemVerilog semantics come from whichever language server is configured.
6. **One goroutine owns editor state.** Parsing, LSP, git, grep and file walks run on workers and return messages tagged with document ID and version. Stale results are dropped, or mapped through later changes.
7. **Commands are named functions in one registry.** Keymap, `:` prompt, palette, hints, macros and dot repeat all use it.
8. **Config:** heka's own `~/.config/heka/config.toml` and `languages.toml`, unknown keys rejected with a line number. Theme files use the Helix/Mitos TOML format, so `zenbones.toml` works unchanged. Default keymap is Helix-like.
9. **A project is not a workspace.** The project is what heka lists and searches, found with `project-markers` from where it was started. A workspace is what one language server works on, found with its `roots` from the file. A project can have several.

## Layout

```
main.go
internal/text      rope, graphemes, display width, UTF-16 conversion
internal/edit      Range, Selection, ChangeSet, Transaction, History
internal/editor    Document, View, split tree, modes, registers, commands, keymap, macros
internal/disk      writing files: the old or the new, never a part, and what else a file has
internal/state     what is kept between sessions: position, undo tree, recovery
internal/syntax    languages, trees, their queries, textobjects, indent
internal/lsp       JSON-RPC client, protocol types in use, server lifecycle
internal/git       HEAD blob, line diff, hunks, branch, status
internal/picker    fuzzy match, sources (files, buffers, grep, symbols, diagnostics)
internal/snippet   parser and tabstops, for both LSP and user files
internal/config    config, languages, theme
internal/term      ultraviolet wrapper: events, cells, lifecycle, clipboard, termcompat
internal/ui        event loop, view painting, popups, prompt, pickers
```

### Reuse

- `sprout/internal/tui/termcompat.go` and its test: rewrites HPA and SD for old tmux. Goes in `internal/term`; M0 checks that it can wrap the output of an ultraviolet `Console`.
- `sprout/internal/tui/prompt.go` and `picker.go`: the starting point for prompt editing and picker behaviour. Their logic carries over, but their lipgloss drawing does not.
- `sprout/.github/workflows/ci.yml`, `.goreleaser.yaml`, `AGENTS.md`, `LICENSE`: same CI, static builds, branch rules and UK spelling.
- `github.com/sourcegraph/jsonrpc2`, already used by sigils. Write LSP types by hand: the glsp 3.16 package lacks inlay hints.
- Helix `.scm` queries (MPL-2.0): keep in their own directory with their licence. Check node names against gotreesitter's grammar revisions. SystemVerilog queries come from its own grammar (MIT) instead.

## Roadmap

Each milestone ends with something usable and tagged. Work is cut into one-change branches off `devel`.

### M0: Spikes (done, 2026-12-19, Apple Silicon)

**Parsing** with gotreesitter, full parse and one-character edit, in ms:

| File | Lines | Bundled `verilog` | `tree-sitter-systemverilog` |
|---|---|---|---|
| ibex_core.sv | 2,570 | 67 / 8.7, one error over the whole file | 77 (first parse, see below) / 3.4, 9 small errors |
| cva6.sv | 1,944 | 17 / 16, 34% of bytes in errors | 2.1 / 2.0, clean |
| riscv_asm_program_gen.sv | 1,645 | 47 / 42, one error over the whole file | 3.4 / 3.1, clean |
| bsg_scatter_gather.sv | 16,717 | 129 / 165, 14% of bytes in errors | 30 / 30, clean |
| UVM package | 46,971 | 875 / 899, one error over the whole file | 69 / 67, clean |

Go files parse cleanly: 5.0 / 0.13 for 4,319 lines, 108 / 0.38 for 110,076.

- The C runtime gives the same errors with each grammar, so they come from the grammars and cgo would not help.
- Over 12 open source projects (3,769 files), 90% of files parse with no error and 13 files have more than 10% of their bytes in errors. The 99th percentile parse is under 5 ms in every project. The worst file under 10,000 lines took 35 ms (a covergroup file).
- With half-typed code in the middle of a file, the highlight query still gives at least 97% of its captures.
- The converted grammar is not certified by gotreesitter, so each edit is a full reparse. That is fast enough up to about 10,000 lines. Larger files need edits to be debounced.
- The first use in a process costs about 0.45 s (loading, first parse, first query). Do it on a worker and show plain text until it is done.
- Convert the grammar with a checked-in script that pins its commit (tested: `2cb57bd`).
- Helix's Go queries need small edits: `method_spec` is not in this grammar revision, and `#not-kind-eq?` is unsupported. Helix's Verilog queries are for the other grammar, so start from the ones in tree-sitter-systemverilog, which has highlights only.

**Rendering**, 200x60, densely styled, in tmux 3.8: passes.

- Use `uv.Terminal` for input and lifecycle, but drive `uv.TerminalRenderer` directly. `uv.TerminalScreen` never enables scroll optimisation: 44 KB and 130 ms p99 per one-line scroll, against 3.5 KB and 3 ms.
- With frames paced at 8 ms, the worst key to frame time under a key flood was 13 ms.
- Termcompat wraps the `Console` output with one extra method, `Name()`, and no HPA or SD reached the terminal.
- Resize, suspend, resume and restore after a panic all work.
- **Not checked:** real tmux 2.7 over ssh. Do this on a RHEL 8 host before M2 ends.

### M1: Core library, no UI (done)

- `text` and `edit`: rope, selections (merge, normalise, primary), transactions (apply, invert, compose, map), history.
- Fuzz the rope against a plain `[]byte`. Property tests: `invert(apply(x)) == x`, and compose equals applying in sequence.

### M2: Usable editor

Done: the terminal layer, files, buffers, modes, motions, registers, undo,
search, the prompt, line numbers, a plain statusline, and what is kept between
sessions (the position, the undo tree and recovery), and themes, with a choice of those of Helix built in and browsed with :theme. The mouse works, and splits came early, from M4. Left:
the check on tmux 2.7.

- Open, edit, save (atomic write that keeps mode and symlinks; detect changes on disk), several buffers, normal/insert/select modes.
- Word, line, find-char and paragraph motions; `x`, `%`, `s`, `S`, `C`, `,`, `;`; registers; undo tree (`u`/`U` along a branch, `alt-u`/`alt-U` and `:earlier`/`:later` through every state); `/` search; `:` prompt.
- View tree that allows splits from the start, even though split commands come in M4.
- Line numbers, statusline, themes, cursor shapes, mouse, bracketed paste, termcompat.
- Clipboard: pbcopy/wl-copy/xclip locally, OSC 52 over ssh. Paste over ssh falls back to the internal register, since many terminals refuse OSC 52 reads.
- Between sessions (`internal/state`): reopen a file where the cursor last was, undo edits made before it was closed, and recover what was not written after a crash, a kill or SIGHUP, so a dropped ssh session loses nothing. The undo tree is stored with the text it belongs to, so a change made by something else becomes one more step in it.
- **Exit:** edit commit messages and notes in heka.

### M3: Syntax and fluent editing

Done, but for the exit below, which takes some weeks of use to tell.

- Background incremental parsing; highlighting limited to the visible range; indentation.
- Languages: Go, SystemVerilog, TOML, YAML, Markdown, JSON, Tcl, Bash.
- Expand/shrink selection, `mi`/`ma` textobjects, `]f`-style jumps. Write proper SystemVerilog textobjects (module, always block, function, parameter, port, instance): the grammar's own queries have none.
- Surround, auto-pairs, comment toggle, indent/dedent, join, case, increment.
- Macros and dot repeat.
- **Exit:** heka is developed in heka, with tests in another pane.

### M4: Navigation and interface

- File picker, buffer picker, command palette, live grep with preview (done).
- Undo tree picker (`space u`), with the difference from the current text (done).
- Jumplist and marks, each with a picker (done).
- Key hints (done).
- Start screen with the logo, which is an image in terminals with the kitty
  graphics protocol, and recent files (done).
- Bufferline, with the separators of the status line (done).
- Indent guides, rulers and visible tabs, each with its symbol (done).
- **Exit:** a multi-file refactor without leaving the editor.

### M5: LSP, reaching daily driver

1. Client lifecycle, root markers (`.sigils.yaml`, `go.mod`), incremental sync, crash restart, log view.
2. Diagnostics: gutter, underline, after the line, statusline counts, picker, `]d`.
3. Goto definition/declaration/references, hover, document and workspace symbols.
4. Completion with the snippet engine, signature help. Loads user snippets in the existing `verilog.json` format. Paths too, with environment variables left as typed, and the words of the open buffers, below what a server knows.
5. Rename and workspace edits, format on save, code actions (organise imports).
6. Everything else in LSP 3.17. heka supports the protocol, not only what gopls and sigils have of it: what those lack is tested with the fake server in `internal/lsp/lsptest`.
   1. Foundations: dynamic registration, watched files, changed settings, progress, questions and documents that a server shows, renaming and deleting files, `willSave`, file operations, workspace folders.
   2. Semantic tokens over tree-sitter (full, delta and range), inlay hints, highlights of the symbol at the cursor, document colours.
   3. Diagnostics that are asked for (document and workspace), related places of a diagnostic.
   4. Formatting of a selection and while typing, linked editing, selection ranges where there is no syntax tree.
   5. Call and type hierarchy, document links, and what inlay hints say and link to when one asks.
   6. Folding: between markers, by the grammar, and by a server where there is none (done).
   7. The rest of completion: defaults of a list, insert or replace, commit characters, label details, edits that come late.

   Left out, as there is nothing in heka for them to act on: inline values (they need a debugger), notebooks and monikers (for indexers). Code lenses are left out by choice.

### M6: Git basics, release v0.1.0

- Done: diff gutter, branch in the statusline, `]g` hunk jumps, staging, unstaging and resetting hunks, a picker of all changes, committing, blame of a line in a popup, the history of a file as a tree with its branches and tags, comparing side by side (with any two commits of the history too), the state of the branch in the statusline, and `:git` with short names, completion and `:git!` for what needs the terminal. Uses the `git` binary for repository data and an in-process line diff for the live gutter.
- Done: `heka health`, and `heka tutorial` with files of its own to practise on.
- README, release workflow.
- **Exit, the daily driver gate:** two weeks of SystemVerilog and Go work without falling back to Helix or Mitos. Keep a list of each fallback; that list is the M7 backlog.

### M7 and beyond

In this order, adjusted by the fallback list:

1. **Hardening:** done. Keys take as long in large files and long lines as in others, and files above 8 MB are not parsed. Soft wrap, as an option and with `:toggle-soft-wrap`. Windows-1252, UTF-16 and byte order marks are kept, also in what is staged, with `:encoding` and `:line-ending`. Drawing does not touch the disk, starting does not wait for recent files on one that is slow, and a file of which only the time has changed is written without asking.
2. **Quicklist and project replace:** done. `ctrl-q` in a picker of places, such as those of a search, of references or of diagnostics, keeps them in a list below the text. `:replace` lists what it would change in the project, of which any line can be left out, and each file has its changes as one step to undo.
3. **File explorer:** done. `space e` shows the project as a tree at the left, which leaves out what searches do and reloads by itself. Files and directories are created, renamed, deleted, staged and unstaged in it, one or several at once. Directories are only read when they are opened, so the size of a project does not matter.
4. **Git review UI:** done. Conflicts are read from the marks in the text, so solving them needs no git, and undo brings one back. `space g m` shows the file between ours and theirs, `heka diff` and `:diff` compare files or versions, and `heka merge` is for `git mergetool`. Left out: comparing directories, and a column for what both sides came from.
5. **Saved sessions:** done. Plain `heka` keeps what is open in a project, and offers it again in the start menu. `:session add` gives it a name, by which `:session`, `space w` and `heka session` open it from anywhere.
6. **Hex:** done. `:xxd` and `heka xxd` show the bytes of a file as `xxd` does, and files that are not text open so. The dump is edited as any text, in either column, and `:w` always writes bytes. Its layout has the options of `xxd`. Searches go by bytes, and `heka diff` shows files that are not text in hex.
7. **Small editing features:** done. `K` and `alt-K` keep or remove selections by a regex, `alt-j` and `alt-k` move lines, `alt-h` and `alt-l` swap arguments and ports, `&` aligns selections, and `space '` brings the last list back. `line-numbers` can be absolute or off, `scrolloff` and `hscrolloff` set what stays in sight around the cursor, and the `.editorconfig` files of a project are followed. TODO, FIXME and XXX stand out in comments, with a list for the project on `space t` and a colour for each word, `:theme-colours` lists the names of colours that the settings take, and `rainbow-brackets` colours brackets by how deep they are. `] space` and `[ space` add empty lines, `g .` goes to the last change, `ctrl-a` goes through the lists in `toggle-words`, `g u` changes the naming style of names, comments go on in the next line, and `g q` or `:reflow` fits comments and text to `text-width`.

## Verification

- **Every change:** `go build ./... && go vet ./... && go mod tidy -diff && go test ./... -race`, gofmt, staticcheck and govulncheck, as in sprout's CI.
- **Core:** fuzzing and property tests (M1).
- **Commands:** table tests in a compact notation, such as `"foo #[b|]#ar"` + keys `wd` gives the expected text and selection. These run without a terminal.
- **Screen:** golden tests on the cell grid, plus sprout's renderer-output compatibility test.
- **LSP:** a scripted fake server for ordering, stale replies and crashes; integration tests against real `gopls` and `sigils`, skipped when not installed.
- **End to end:** drive the real binary in tmux with `send-keys` and `capture-pane`, including tmux 2.7.
- **Performance:** benchmarks for keystroke to frame, reparse and file open, recorded at each milestone.
