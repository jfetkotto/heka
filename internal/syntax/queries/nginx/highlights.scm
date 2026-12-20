; From the grammar nginx, under its licence, with the names of scopes changed.
(value) @variable
(boolean) @constant.builtin.boolean
(location_route) @string.special
(comment) @comment @_spell
(attribute (keyword) @attribute)
[
  (location_modifier)
  "="
] @operator
[
  (keyword)
  "location"
] @keyword
[
  "if"
  "map"
] @keyword.control.conditional
(directive (keyword) @constant)
[
  (auto)
  (constant)
  (level)
  (connection_method)
  (var)
  condition: (condition)
] @variable.builtin
[
  (string_literal)
  (quoted_string_literal)
  (file)
  (mask)
] @string
(directive (variable) @variable.parameter)
(directive (variable (keyword) @variable.parameter))
";" @punctuation.delimiter
[
  (numeric_literal)
  (time)
  (size)
  (cpumask)
] @constant.numeric
[
  "{"
  "}"
] @punctuation.bracket
