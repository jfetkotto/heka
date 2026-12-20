; From Mitos, under the Mozilla Public License 2.0, without comments.
(comment) @comment
(number) @constant.numeric.integer
(bool) @constant.builtin.boolean
(string) @string
(escape_sequence) @constant.character.escape
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
[
  ","
  "."
  ":"
] @punctuation.delimiter
[
  "="
  "=="
  "!="
  "+"
  "+="
  "-="
  "/"
  "/="
  "<"
  ">"
  ">="
  "?"
] @operator
[
  "and"
  "or"
  "not"
  "in"
] @keyword.operator
[
  "if"
  "elif"
  "else"
  "endif"
] @keyword.control.conditional
[
  "foreach"
  "endforeach"
  (keyword_break)
  (keyword_continue)
] @keyword.control.repeat
"@" @punctuation.special
(identifier) @variable
(normal_command
  command: (identifier) @function)
(expression_statement
  property: (identifier) @variable.other.member)
(expression_statement
  property: (identifier) @function.method
  function: (_))
(pair
  key: (identifier) @variable.other.member)
