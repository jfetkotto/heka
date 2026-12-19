# heka

**R**une **u**ses **n**o **e**lectron.

A selection-first modal text editor for the terminal, written in Go and
inspired by [Helix](https://helix-editor.com) and
[Mitos](https://github.com/mitos-editor/mitos).

It is at an early stage: it opens, edits, highlights and saves files, but does
not talk to language servers yet. See the
[roadmap](docs/roadmap.md).

```sh
go run . file ...
```

The keys are much like those of Helix. `:w` writes and `:q` quits.

## Syntax

Go, SystemVerilog, TOML, YAML, Markdown, JSON, Tcl and Bash are highlighted and
indented. Their structure can also be selected:

| Keys | What they do |
|---|---|
| `A-o` `A-i` | expand the selection to the syntax around it, and shrink it again |
| `A-n` `A-p` | select the next or previous piece of syntax |
| `mi` `ma` and a letter | select inside or around an object |
| `]` `[` and a letter | go to the next or previous object |
| `mm` | go to the matching bracket, or from `begin` to `end` |
| `ms(` `mr([` `md(` | add, replace or delete a pair around the selection |
| `C-c` | make lines comments, or undo that |
| `C-a` `C-x` | add to a number, also one like `8'h0f`, or subtract |
| `.` | make the last change again |
| `Q` `q` | record keys, or replay them; `"a` before either picks a register |

The letters are `f` for a function or task, `t` for a type, class or module, `a`
for a parameter, argument or port, `b` for a block, `i` for an instance, `e` for
an entry such as a field or a case, `c` for a comment and `T` for a test. `mi`
and `ma` also take `w` and `W` for a word, `p` for a paragraph, any bracket or
quote, and `m` for the nearest pair.

Without a file, `heka` shows a menu to find one, to open the last one again and
so on. Its keys are beside it, and all others do what they always do.
The logo is an image in terminals with the graphics protocol of kitty, and made
of blocks in others.

## Finding files

`space f` lists the files of the project: the git repository that heka was
started in, without what git ignores, or the directory if it is in none.
`space F` lists those below the working directory only. `space b` lists the open
buffers, with the one to go back to first, and `space o` the files of earlier
sessions.

| Key | |
|---|---|
| `up` `down`, `ctrl-p` `ctrl-n`, `tab` | choose |
| `pageup` `pagedown`, `ctrl-b` `ctrl-f` | choose, a page at a time |
| `enter` | open |
| `ctrl-s` `ctrl-v` | open in a split, below or beside |
| `esc` | leave |

What is typed need not be all of a name: `edgo` finds `editor.go`. Several words
can come in any order, and a capital only finds a capital. `'word` has to be
there as it is, `^word` at the start, `word$` at the end, and `!word` not at
all.

`space /` searches the text of the project's files for a regex, as it is typed,
with the same keys. As with `/`, case only matters if there is a capital in it,
and `n` goes on to the next match once a file is open. Changes that were not
written are searched too. It uses [ripgrep](https://github.com/BurntSushi/ripgrep)
if `rg` is installed, and does without if not.

After `:open`, `:vsplit`, `:hsplit` and `:write`, `tab` goes through the files
that the path could be of, and `/` goes into a directory. `~`, `$NAME` and
`${NAME}` stand for what they do in a shell, and the names of environment
variables are completed too. For a `$` in the name of a file, type `\$`.

## Going to a word

`g w` shows two letters on every word in sight, and typing them selects the
word. The words nearest to the cursor have the first letters. In select mode the
selection is extended to the word instead.

## Going back

A search, `gg`, opening another file and everything else that goes far adds
where it was from to the jumps. Each split has its own.

| Key | |
|---|---|
| `ctrl-o` `ctrl-i` | go back, and forward again (`tab` too, as many terminals cannot tell it from `ctrl-i`) |
| `ctrl-s` | add this place to the jumps |
| `space j` | choose from the jumps, the latest first |
| `M` and a character | mark this place with it |
| `'` and a character | go to the mark |
| `alt-m` | remove the mark on this line, the last set if there are several |
| `space m` | choose from the marks |

In both lists `ctrl-x` removes the chosen one. Marks are for all files: `'a`
opens the one that it is in. Jumps and marks move with the text as it is edited.
Marks are kept for the next session, jumps are not.

Lines with a mark show it left of their number, in the style `ui.gutter.mark` of
the theme, or else `ui.virtual.jump-label`.

## Going back in time

`u` undoes and `U` does it again. A change made after undoing starts a new
branch beside what was undone, so nothing is ever lost: `alt-u` and `alt-U` go
through every state in the order they were made, whichever branch they are on.

`space u` lists all of them, the latest first, with their branches beside them,
what each changed, how long ago, and which is in the file. Next to the list is
what going to the chosen one would change. Typing finds states by the text that
they added or removed. `enter` goes there, and `esc` changes nothing.

## Finding commands

`space ?` lists every command with what it does and its keys, and `enter` runs
it. It can be found by any of that but the keys: `clipboard` gives all that have
to do with it. Those that start with a `:` are for the `:` prompt.

## What is kept between sessions

A file opens where the cursor last was in it, and its undo history is still
there: `u` goes back through edits from earlier sessions, and through changes
that something else made to the file in between. After a crash, a kill or a
dropped connection, heka says so when the file is next opened, and `:recover`
brings back what was not written.

Marks are there as well. If something else changed the file in between, a mark
goes to the nearest line that is as the marked one was.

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
auto-pairs = true # type brackets and quotes in twos
key-hints = true # show what can follow space, g and other first keys

[editor.cursor-shape] # block, bar or underline
normal = "block"
select = "underline"
insert = "bar"
```

### Buffer line

With more than one file open, the first row shows all of them, and `[+]` beside
those with changes that are not written. `g n` and `g p` go to the next and the
previous one, and a click on one goes to it.

```toml
[editor.bufferline]
show = "multiple" # or "always", or "never"
section-separators = "none"
component-separators = "bar"
```

The separators can be all that those of the status line below can. Section
separators go on both sides of the file in view, if the theme gives it another
background than the rest, and component separators between the others. The
styles are `ui.bufferline`, `ui.bufferline.active` and
`ui.bufferline.background`.

### Status line

It has sections as lualine has: `a`, `b` and `c` on the left and `x`, `y` and
`z` on the right, where `a` and `z` have the colour of the mode. Each is a list
of what to show: `file`, `indent`, `keys` (those typed so far of a command),
`language`, `line-ending`, `lines`, `mode`, `percent`, `position`, `recording`
and `selections`. These are the defaults:

```toml
[editor.statusline]
a = ["mode"]
b = []
c = ["file"]
x = ["keys", "recording", "selections", "language"]
y = ["position"]
z = ["percent"]
section-separators = "none"
component-separators = "bar"
```

Section separators go between sections with different backgrounds, and component
separators between the things in one section. Both can be:

| Name | Symbols |
|---|---|
| `none` | |
| `bar` `dot` `slash` | `│` `·` `/` |
| `block` | `▌` `▐`, or `▏` `▕` between components |
| `arrow` `round` `slant` | the powerline shapes, which need a [Nerd Font](https://www.nerdfonts.com) |

or symbols of your own: `"»"`, or one for each side as in `"» «"`.

Sections `b` and `y` have the style `ui.statusline.section` of the theme, and
the thin separators `ui.statusline.separator`. Without the first, they look as
the rest of the line does.

### Themes

The lists that open over the text have a border in the colour that the theme
gives normal mode, or in the style `ui.picker.border` if it has that.

These themes come with heka, most in several variants: catppuccin, everforest,
github, gruvbox, gruvbox material, kanagawa, nord, rose pine, seoul256,
tokyonight and zenbones. Type
`:theme ` and go through them with tab and shift-tab: each shows at once, enter
takes it and escape goes back. Typing part of a name narrows them down.

Your own go in `~/.config/heka/themes`, in the format of Helix: a theme made
for Helix or Mitos works when copied there. One with the name of a theme that
comes with heka replaces it, and can inherit from it by the same name.

The status line has the background of the editor in the themes that come with
heka. For another, write a theme such as `~/.config/heka/themes/nord.toml`:

```toml
inherits = "nord"
"ui.statusline" = { bg = "nord1" }
"ui.statusline.inactive" = { fg = "nord8", bg = "nord1" }
```

Where the themes come from, and their licences, is in
[internal/config/themes](internal/config/themes/README.md).
