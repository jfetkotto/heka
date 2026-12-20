; From Mitos, under the Mozilla Public License 2.0, without comments.
(if_statement
  [
    "if"
    "then"
    "end"
  ] @keyword.control.conditional)
(elseif_statement
  [
    "elseif"
    "then"
    "end"
  ] @keyword.control.conditional)
(else_statement
  [
    "else"
    "end"
  ] @keyword.control.conditional)
(for_statement
  [
    "for"
    "do"
    "end"
  ] @keyword.control.repeat)
(while_statement
  [
    "while"
    "do"
    "end"
  ] @keyword.control.repeat)
(repeat_statement
  [
    "repeat"
    "until"
  ] @keyword.control.repeat)
(do_statement
  [
    "do"
    "end"
  ] @keyword)
"return" @keyword.control.return
[
  "in"
  "local"
  "global"
  (break_statement)
  "goto"
] @keyword
(function_declaration
  [
    "function"
    "end"
  ] @keyword.function)
(function_definition
  [
    "function"
    "end"
  ] @keyword.function)
[
  "not"
  "and"
  "or"
] @keyword.operator
[
  "="
  "~="
  "=="
  "<="
  ">="
  "<"
  ">"
  "+"
  "-"
  "%"
  "/"
  "//"
  "*"
  "^"
  "&"
  "~"
  "|"
  ">>"
  "<<"
  ".."
  "#"
] @operator
[
  ","
  "."
  ":"
  ";"
] @punctuation.delimiter
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
(identifier) @variable
((identifier) @variable.builtin
  (#eq? @variable.builtin "self"))
(variable_list
  (attribute
    "<" @punctuation.bracket
    (identifier) @attribute
    ">" @punctuation.bracket))
[
  (false)
  (true)
] @constant.builtin.boolean
(nil) @constant.builtin
(vararg_expression) @constant
((identifier) @constant
  (#match? @constant "^[A-Z][A-Z_0-9]*$"))
(field
  name: (identifier) @variable.other.member)
(dot_index_expression
  field: (identifier) @variable.other.member)
(parameters
  (identifier) @variable.parameter)
(function_call
  (identifier) @function.builtin.call
  (#any-of? @function.builtin.call
    "assert" "collectgarbage" "dofile" "error" "getfenv" "getmetatable" "ipairs" "load" "loadfile"
    "loadstring" "module" "next" "pairs" "pcall" "print" "rawequal" "rawget" "rawset" "require"
    "select" "setfenv" "setmetatable" "tonumber" "tostring" "type" "unpack" "xpcall"))
(function_declaration
  name: [
    (identifier) @function.definition
    (dot_index_expression
      field: (identifier) @function.definition)
  ])
(function_declaration
  name: (method_index_expression
    method: (identifier) @function.method.definition))
(assignment_statement
  (variable_list
    .
    name: [
      (identifier) @function
      (dot_index_expression
        field: (identifier) @function)
    ])
  (expression_list
    .
    value: (function_definition)))
(table_constructor
  (field
    name: (identifier) @function
    value: (function_definition)))
(dot_index_expression
  field: (identifier) @variable.other.member)
(function_call
  name: [
    (identifier) @function.call
    (dot_index_expression
      field: (identifier) @function.call)
    (method_index_expression
      method: (identifier) @function.method.call)
  ])
(assignment_statement
  (variable_list
    name: (identifier) @function)
  (expression_list
    value: (function_definition)))
(method_index_expression
  method: (identifier) @function.method)
(comment) @comment
(string) @string
(escape_sequence) @constant.character.escape
(number) @constant.numeric.integer
(label_statement) @label
(field
  .
  (identifier) @variable.other.member
  (_))
(hash_bang_line) @comment
