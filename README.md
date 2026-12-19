# heka

**R**une **u**ses **n**o **e**lectron.

A selection-first modal text editor for the terminal, written in Go and
inspired by [Helix](https://helix-editor.com) and
[Mitos](https://github.com/mitos-editor/mitos).

It is at an early stage: it opens, edits and saves files, but has no syntax
highlighting or language servers yet. See the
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

`heka setup` writes `~/.config/heka/config.toml` (or
`$XDG_CONFIG_HOME/heka/config.toml`) with the defaults, unless there is one
already:

```toml
theme = "default" # the terminal's own colours

[editor]
restore-position = true # if false, g ' still goes there
persistent-undo = true

[editor.cursor-shape] # block, bar or underline
normal = "block"
select = "underline"
insert = "bar"
```

These themes come with heka, most in several variants: catppuccin, everforest,
github, gruvbox, gruvbox material, kanagawa, nord, rose pine, seoul256,
tokyonight and zenbones. Type
`:theme ` and go through them with tab and shift-tab: each shows at once, enter
takes it and escape goes back. Typing part of a name narrows them down.

Your own go in `~/.config/heka/themes`, in the format of Helix: a theme made
for Helix or Mitos works when copied there. One with the name of a theme that
comes with heka replaces it, and can inherit from it by the same name.

Where the themes come from, and their licences, is in
[internal/config/themes](internal/config/themes/README.md).
