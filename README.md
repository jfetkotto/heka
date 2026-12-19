# heka

**R**une **u**ses **n**o **e**lectron.

A selection-first modal text editor for the terminal, written in Go and
inspired by [Helix](https://helix-editor.com) and
[Mitos](https://github.com/mitos-editor/mitos).

It is at an early stage: it opens, edits and saves files, but has no syntax
highlighting, themes or language servers yet. See the
[roadmap](docs/roadmap.md).

```sh
go run . file ...
```

The keys are much like those of Helix. `:w` writes and `:q` quits.

## What is kept between sessions

A file opens where the cursor last was in it, and its undo history is still
there: `u` goes back through edits from earlier sessions, and through changes
that something else made to the file in between. After a crash, a kill or a
dropped connection, heka says so when the file is next opened, and `:recover`
brings back what was not written.

This is kept in `~/.local/state/heka` (or `$XDG_STATE_HOME/heka`), readable
only by you. It holds text from the files, also text that was deleted from
them. Turning `persistent-undo` off stops that, except for the recovery of
changes that were never written. Files inside `.git`, such as commit messages,
keep only what is needed for recovery.

## Settings

`~/.config/heka/config.toml`, shown with the defaults:

```toml
[editor]
restore-position = true # if false, g ' still goes there
persistent-undo = true
```
