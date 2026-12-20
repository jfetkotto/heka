; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 2 patterns, for nodes that the grammar heka uses does not have.
(identifier) @variable
[
  "package"
  "import"
] @keyword.control.import
(package_identifier) @namespace
(import_spec
  [
    "."
    "_"
  ] @punctuation.special)
[
  (attr_path)
  (package_path)
] @string.special.url
(attribute) @attribute
[
  "if"
  "else"
] @keyword.control.conditional
"try" @keyword.control.exception
"for" @keyword.control.repeat
(for_clause
  "_" @punctuation.special)
"let" @keyword
"in" @keyword.operator
[
  "+"
  "-"
  "*"
  "/"
  "|"
  "&"
  "||"
  "&&"
  "=="
  "!="
  "<"
  "<="
  ">"
  ">="
  "=~"
  "!~"
  "!"
  "="
] @operator
(field
  (label
    (identifier) @variable.other.member))
(selector_expression
  (_)
  (identifier) @variable.other.member)
(call_expression
  function: (identifier) @function.call)
(call_expression
  function: (selector_expression
    (_)
    (identifier) @function.call))
(call_expression
  function: (builtin_function) @function.call)
(builtin_function) @function.builtin
(primitive_type) @type.builtin
((identifier) @type
  (#match? @type "^_?#"))
[
  (slice_type)
  (pointer_type)
] @type
[
  ","
  ":"
] @punctuation.delimiter
[
  "{"
  "}"
  "["
  "]"
  "("
  ")"
] @punctuation.bracket
[
  (ellipsis)
  "?"
] @punctuation.special
(string) @string
[
  (escape_char)
  (escape_unicode)
] @constant.character.escape
(number) @constant.numeric
(float) @constant.numeric.float
(si_unit
  (float)
  (_) @string.special.symbol)
(boolean) @constant.builtin.boolean
[
  (null)
  (top)
  (bottom)
] @constant.builtin
(interpolation
  "\\(" @punctuation.special
  (_)
  ")" @punctuation.special)
(interpolation
  "\\("
  (identifier) @variable
  ")")
(comment) @comment
