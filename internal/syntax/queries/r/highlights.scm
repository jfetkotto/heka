; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable
(extract_operator
  rhs: (identifier) @variable.other.member)
(integer) @constant.numeric.integer
(complex) @constant.numeric
[
  (float)
  (nan)
  (inf)
] @constant.numeric.float
[
  (true)
  (false)
] @constant.builtin.boolean
[
  (na)
  (null)
  (dots)
  (dot_dot_i)
] @constant.builtin
(string) @string
(string
  (string_content
    (escape_sequence) @constant.character.escape))
(comment) @comment
[
  "!"
  "!="
  "$"
  "&"
  "&&"
  "*"
  "**"
  "+"
  "-"
  "->"
  "->>"
  "/"
  ":"
  "::"
  ":::"
  ":="
  "<"
  "<-"
  "<<-"
  "<="
  "="
  "=="
  ">"
  ">="
  "?"
  "@"
  "^"
  "special"
  "|"
  "|>"
  "||"
  "~"
] @operator
(function_definition
  name: "\\" @operator)
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
  "[["
  "]]"
] @punctuation.bracket
(comma) @punctuation.delimiter
(binary_operator
  lhs: (identifier) @function
  operator: "<-"
  rhs: (function_definition))
(binary_operator
  lhs: (identifier) @function
  operator: "="
  rhs: (function_definition))
(call
  function: (identifier) @function.call)
(call
  function: (namespace_operator
    rhs: (identifier) @function.call))
(parameters
  (parameter
    name: (identifier) @variable.parameter))
(arguments
  (argument
    name: (identifier) @variable.parameter))
(namespace_operator
  lhs: (identifier) @namespace)
[
  "in"
  (next)
  (break)
] @keyword
(call
  function: (identifier) @keyword.control.return
  (#eq? @keyword.control.return "return"))
[
  "if"
  "else"
] @keyword.control.conditional
[
  "while"
  "repeat"
  "for"
] @keyword.control.repeat
"function" @keyword.function
(call
  function: (extract_operator
    rhs: (identifier) @function.method.call))
