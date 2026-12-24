![heka](img/readme-banner-light.png)

# heka

A selection-first modal text editor for the terminal.

Inspired by [Helix](https://helix-editor.com) and [Mitos](https://github.com/mitos-editor/mitos), with some features pruned and some added.

# Pruned

+ DAP - I work as a silicon engineer, I mainly edit SystemVerilog and UPF. Debuggers aren't really needed in this context and they are just extra complexity
+ Themes - Only some of the themes of Helix are built in. Any other works when copied to `$XDG_CONFIG_HOME/heka/themes`

# Added

+ Improved undo - `<space> u` brings up a visual undo menu, showing the undo tree
+ Git integration - Git history, commands, staging, committing.
+ Vim style marks - `Ma` will mark as `a`, `'a` goes to the mark, `<space> m` opens the mark selector

# Licence

heka's own code is under the BSD 3-Clause licence, in [LICENSE](LICENSE).[^1] Some of
what comes with it is the work of others, and stays under their licences:

+ Most themes are from Helix, under the Mozilla Public License 2.0. The
  [themes README](internal/config/themes/README.md) has the details.
+ Most syntax queries, and the list of languages, are from Helix and Mitos, also
  under the Mozilla Public License 2.0. See the
  [queries README](internal/syntax/queries/README.md).
+ The grammars, and their scanners that were ported to Go, are under the licences in
  [GRAMMARS.txt](internal/syntax/licenses/GRAMMARS.txt), mostly MIT.
+ The modules that heka is built with, and Go, are under the licences in
  [MODULES.txt](licenses/MODULES.txt), MIT and BSD.

[^1]: Some early code that followed Helix closely was rewritten before the first release.
