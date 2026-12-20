# Queries

They say what each part of a syntax tree is, in the scopes that Helix themes
have styles for. Where two patterns match the same node, the later one counts.

`systemverilog/` is from the grammar, changed as its first lines say, and
under the MIT licence that `../licenses/GRAMMARS.txt` has. The text objects in every
`textobjects.scm` of the languages in `../language.go` are heka's own, and the
other queries of those are from
[Helix](https://github.com/helix-editor/helix), version 25.07.1, under the
Mozilla Public License 2.0 in `LICENSE`. They are unchanged, but for `go`,
where `method_spec` is called `method_elem` in the grammar that heka uses.

The queries of all other languages began as copies of those in
[Mitos](https://github.com/mitos-editor/mitos) at `49e1c14`, a fork of Helix, under
the same licence, or of those that come with the grammar, under its licence in
`../licenses`. The first lines of each say which. They are heka's to change now, and
`../../../docs/updating-grammars.md` says how.

A text object has a capture `name.around` for all of it. What is inside it is
`name.inside`, or between `name.open` and `name.close`, or else all of it.
