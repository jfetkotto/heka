# Queries

They say what each part of a syntax tree is, in the scopes that Helix themes
have styles for. Where two patterns match the same node, the later one counts.

`systemverilog/` is from the grammar, changed as its first lines say, and
under the MIT licence in `../systemverilog/LICENSE`. The text objects in every
`textobjects.scm` are heka's own. The others are from
[Helix](https://github.com/helix-editor/helix), version 25.07.1, under the
Mozilla Public License 2.0 in `LICENSE`. They are unchanged, but for `go`,
where `method_spec` is called `method_elem` in the grammar that heka uses.

A text object has a capture `name.around` for all of it. What is inside it is
`name.inside`, or between `name.open` and `name.close`, or else all of it.
