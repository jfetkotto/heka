; From the grammar luau, under its licence, with the names of scopes changed.
(hash_bang_line) @keyword.directive
(identifier) @variable
(builtin_type) @type.builtin
(number) @constant.numeric
(string) @string
(nil) @constant.builtin
(vararg_expression) @variable.builtin
"return" @keyword.control.return
[
  "local"
  "type"
  "export"
] @keyword
(do_statement
  [
    "do"
    "end"
  ] @keyword)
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
[
  (break_statement)
  (continue_statement)
] @keyword.control.repeat
(if_statement
  [
    "if"
    "elseif"
    "else"
    "then"
    "end"
  ] @keyword.control.conditional)
(if_expression
  [
    "if"
    "then"
  ] @keyword.control.conditional)
(elseif_statement
  [
    "elseif"
    "then"
    "end"
  ] @keyword.control.conditional)
(elseif_clause
  [
    "elseif"
    "then"
  ] @keyword.control.conditional)
(else_statement
  [
    "else"
    "end"
  ] @keyword.control.conditional)
(else_clause
  "else" @keyword.control.conditional)
(for_statement
  [
    "for"
    "do"
    "end"
  ] @keyword.control.repeat)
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
  "and"
  "not"
  "or"
  "in"
  "typeof"
] @keyword.operator
[
  "+"
  "-"
  "*"
  "/"
  "%"
  "^"
  "#"
  "=="
  "~="
  "<="
  ">="
  "<"
  ">"
  "="
  "&"
  "|"
  "?"
  "//"
  ".."
  "+="
  "-="
  "*="
  "/="
  "%="
  "^="
  "..="
  "//="
] @operator
(type
  (identifier) @type)
(type
  (generic_type
    (identifier) @type))
((identifier) @type
  (#lua-match? @type "^[A-Z]"))
(type_definition
  "type"
  .
  (type) @type
  "=")
((identifier) @constant
  (#lua-match? @constant "^[A-Z][A-Z_0-9]+$"))
((identifier) @constant.builtin
  (#eq? @constant.builtin "_VERSION"))
((identifier) @variable.builtin
  (#eq? @variable.builtin "self"))
"..." @variable.builtin
((identifier) @namespace
  (#any-of? @namespace "_G" "debug" "io" "jit" "math" "os" "package" "string" "table" "utf8"))
((identifier) @keyword.control
  (#eq? @keyword.control "coroutine"))
(field
  name: (identifier) @variable.other.member)
(dot_index_expression
  field: (identifier) @variable.other.member)
(object_type
  (identifier) @variable.other.member)
(table_constructor
  [
    "{"
    "}"
  ] @constructor)
(parameter
  .
  (identifier) @variable.parameter)
(function_type
  (identifier) @variable.parameter)
(function_call
  name: (identifier) @function)
(function_declaration
  name: (identifier) @function)
(function_call
  name:
    (dot_index_expression
      field: (identifier) @function))
(function_declaration
  name:
    (dot_index_expression
      field: (identifier) @function))
(method_index_expression
  method: (identifier) @function.method)
(function_call
  (identifier) @function.builtin
  (#any-of? @function.builtin
    "assert" "collectgarbage" "dofile" "error" "getfenv" "getmetatable" "ipairs"
    "load" "loadfile" "loadstring" "module" "next" "pairs" "pcall" "print"
    "rawequal" "rawget" "rawlen" "rawset" "require" "select" "setfenv" "setmetatable"
    "tonumber" "tostring" "type" "unpack" "xpcall" "typeof"
    "__add" "__band" "__bnot" "__bor" "__bxor" "__call" "__concat" "__div" "__eq" "__gc"
    "__idiv" "__index" "__le" "__len" "__lt" "__metatable" "__mod" "__mul" "__name" "__newindex"
    "__pairs" "__pow" "__shl" "__shr" "__sub" "__tostring" "__unm"))
[
  (false)
  (true)
] @constant.builtin.boolean
[
  ";"
  ":"
  "::"
  ","
  "."
  "->"
] @punctuation.delimiter
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
(variable_list
  attribute:
    (attribute
      ([
        "<"
        ">"
      ] @punctuation.bracket
        (identifier) @attribute)))
(generic_type
  [
    "<"
    ">"
  ] @punctuation.bracket)
(generic_type_list
  [
    "<"
    ">"
  ] @punctuation.bracket)
(comment) @comment @_spell
((comment) @comment.block.documentation
  (#lua-match? @comment.block.documentation "^[-][-][-]"))
((comment) @comment.block.documentation
  (#lua-match? @comment.block.documentation "^[-][-](%s?)@"))
(function_call
  (dot_index_expression
    field: (identifier) @_method
    (#any-of? @_method "find" "format" "match" "gmatch" "gsub"))
  arguments:
    (arguments
      .
      (_)
      .
      (string
        content: _ @string.regexp)))
(function_call
  (method_index_expression
    method: (identifier) @_method
    (#any-of? @_method "find" "format" "match" "gmatch" "gsub"))
  arguments:
    (arguments
      .
      (string
        content: _ @string.regexp)))
