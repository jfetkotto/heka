; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 4 patterns, for nodes that the grammar heka uses does not have.
(identifier) @variable.builtin
(scope_access
  field: (_) @variable.other.member)
[
  "if"
  "else"
] @keyword.control.conditional
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
[
  "."
  ","
] @punctuation.delimiter
(string) @string
[
  (integer)
  (hex)
] @constant.numeric
(boolean) @constant.builtin.boolean
(comment) @comment
