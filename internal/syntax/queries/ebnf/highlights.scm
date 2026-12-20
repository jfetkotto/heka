; From Mitos, under the Mozilla Public License 2.0, without comments.
(terminal) @string
(special_sequence) @string.special
(integer) @constant.numeric.integer
(comment) @comment.block
(identifier) @variable
[
  ";"
  ","
] @punctuation.delimiter
[
  "|"
  "*"
  "-"
] @operator
"=" @keyword.operator
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
