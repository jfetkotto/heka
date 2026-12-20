; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable.builtin
(scope_access
  field: (_) @variable.other.member)
(call
  target: (_) @function.call)
[
  "if"
  "else"
] @keyword.control.conditional
[
  (assign_op)
  (arithmetic_binary_op)
  (comparison_binary_op)
  (equivalence_binary_op)
  (logical_and_binary_op)
  (logical_or_binary_op)
  (negation_unary_op)
] @operator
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
(string_escape) @constant.character.escape
(string_expansion
  [
    "$"
    "${"
    "}"
  ] @constant.character.escape)
[
  (integer)
  (hex)
] @constant.numeric
(boolean) @constant.builtin.boolean
(comment) @comment
