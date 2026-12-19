# heka

A selection-first modal text editor for the terminal.

Inspired by [Helix](https://helix-editor.com) and
[Mitos](https://github.com/mitos-editor/mitos), with some features left out and
some added.

# Removed features

+ DAP - I work as a silicon engineer, I mainly edit SystemVerilog and UPF. Debuggers aren't really needed in this context and they are just extra complexity, showing the undo tree
+ Themes - A lot of built in Helix themes have been removed, you can always add them back via `$XDG_CONFIG_HOME/heka/themes`

# Added features

+ Improved undo - `<space> u` brings up a visual undo menu, showing the undo tree
+ Vim style marks - `Ma` will mark as `a`, `'a` goes to the mark, `<space> m` opens the mark selector
