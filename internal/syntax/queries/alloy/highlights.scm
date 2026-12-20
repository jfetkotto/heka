; From Mitos, under the Mozilla Public License 2.0, without comments.
(boolean) @constant.builtin.boolean
(comment) @comment
(string) @string
(number) @constant.numeric
(null) @constant.builtin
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
"=" @operator
(function
  name: (identifier) @function)
(attribute
  (identifier) @variable.other.member)
(block
  (identifier) @type.builtin)
