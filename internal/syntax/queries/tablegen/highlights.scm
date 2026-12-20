; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 5 patterns, for nodes that the grammar heka uses does not have.
[
  (comment)
  (multiline_comment)
] @comment
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
  "<"
  ">"
] @punctuation.bracket
[
  ","
  ";"
  "."
] @punctuation.delimiter
[
  "#"
  "-"
  "..."
  ":"
] @operator
["=" "!cond"] @function
[
  "true"
  "false"
] @constant.builtin.boolean
"?" @constant.builtin
(var) @variable
(template_arg
  (identifier) @variable.parameter)
(type) @type
"code" @type.builtin
[
  "class"
  "field"
  "let"
  "defvar"
  "def"
  "defset"
  "defvar"
  "deftype"
  "assert"
  "dump"
] @keyword
[
  "let"
  "in"
  "foreach"
  "if"
  "then"
  "else"
] @keyword.operator
"include" @keyword.control.import
[
  "multiclass"
  "defm"
] @namespace
