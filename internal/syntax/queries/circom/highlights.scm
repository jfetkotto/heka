; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable
(pragma_directive) @keyword.directive
(include_directive) @keyword.directive
(string) @string
(int_literal) @constant.numeric.integer
(comment) @comment
(function_definition
  name: (identifier) @keyword.function)
(template_definition
  name: (identifier) @keyword.function)
(main_component_definition) @constructor
(call_expression
  .
  (identifier) @function.call)
(parameter
  name: (identifier) @variable.parameter)
(member_expression
  property: (property_identifier) @variable.other.member)
[
  "signal"
  "var"
  "component"
] @keyword.storage.type
"include" @keyword.control.import
[
  "public"
  "input"
  "output"
] @keyword.storage.modifier
[
  "for"
  "while"
] @keyword.control.repeat
[
  "if"
  "else"
] @keyword.control.conditional
"return" @keyword.control.return
[
  "function"
  "template"
] @keyword.function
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
  ";"
] @punctuation.delimiter
[
  "="
  "?"
  "&&"
  "||"
  "!"
  "<"
  ">"
  "<="
  ">="
  "=="
  "!="
  "+"
  "-"
  "*"
  "**"
  "/"
  "\\"
  "%"
  "+="
  "-="
  "*="
  "**="
  "/="
  "\\="
  "%="
  "++"
  "--"
  "&"
  "|"
  "~"
  "^"
  ">>"
  "<<"
  "&="
  "|="
  "^="
  ">>="
  "<<="
] @operator
[
  "<=="
  "==>"
  "<--"
  "-->"
  "==="
] @operator
