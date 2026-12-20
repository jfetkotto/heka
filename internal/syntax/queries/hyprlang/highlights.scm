; From Mitos, under the Mozilla Public License 2.0, without comments.
(comment) @comment
[
  "source"
  "exec"
  "exec-once"
] @function.builtin
(keyword
  (name) @keyword)
(assignment
  (name) @variable.other.member)
(section
  (name) @namespace)
(section
  device: (device_name) @type)
(variable) @variable
"$" @punctuation.special
(boolean) @constant.builtin.boolean
[
  (string)
  (string_literal)
] @string
(mod) @constant
[
  "rgb"
  "rgba"
] @function.builtin
[
  (number)
  (legacy_hex)
  (angle)
  (hex)
] @constant.numeric
"deg" @type
[
  ","
  ";"
] @punctuation.delimiter
[
  "("
  ")"
  "{"
  "}"
  "["
  "]"
] @punctuation.bracket
[
  "="
  "-"
  "+"
] @operator
(window_rule
  (name) @keyword)
