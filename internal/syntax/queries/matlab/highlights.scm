; From Mitos, under the Mozilla Public License 2.0, without comments.
"classdef" @keyword.storage.type
[
  "arguments"
  "end"
  "enumeration"
  "events"
  "global"
  "methods"
  "persistent"
  "properties"
] @keyword
(events
  (identifier) @constant)
(attribute
  (identifier) @constant)
"~" @constant.builtin
(superclass
  "."
  (identifier) @variable.other.member)
(property_name
  "."
  (identifier) @variable.other.member)
(property
  name: (identifier) @variable.other.member)
(class_definition
  name: (identifier) @type)
(attributes
  (identifier) @constant)
(enum
  .
  (identifier) @type.enum.variant)
(function_definition
  "function" @keyword.function
  name: (identifier) @function.definition
  [
    "end"
    "endfunction"
  ]? @keyword.function)
(function_signature
  name: (identifier) @function.declaration)
(function_call
  name: (identifier) @function.call)
(handle_operator
  (identifier) @function)
(validation_functions
  (identifier) @function)
(command
  (command_name) @function.macro)
(command_argument) @string
(return_statement) @keyword.control.return
(assignment
  left: (_) @variable)
(multioutput_variable
  (_) @variable)
(function_arguments
  (identifier) @variable.parameter)
(if_statement
  [
    "if"
    "end"
  ] @keyword.control.conditional)
(elseif_clause
  "elseif" @keyword.control.conditional)
(else_clause
  "else" @keyword.control.conditional)
(switch_statement
  [
    "switch"
    "end"
  ] @keyword.control.conditional)
(case_clause
  "case" @keyword.control.conditional)
(otherwise_clause
  "otherwise" @keyword.control.conditional)
(break_statement) @keyword.control.conditional
(for_statement
  [
    "for"
    "parfor"
    "end"
  ] @keyword.control.repeat)
(while_statement
  [
    "while"
    "end"
  ] @keyword.control.repeat)
(continue_statement) @keyword.control.repeat
(try_statement
  [
    "try"
    "end"
  ] @keyword.control.exception)
(catch_clause
  "catch" @keyword.control.exception)
[
  ";"
  ","
  "."
] @punctuation.delimiter
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
(escape_sequence) @constant.character.escape
(formatting_sequence) @constant.character.escape
(string) @string
(number) @constant.numeric.float
(unary_operator
  [
    "+"
    "-"
  ] @constant.numeric.float)
[
  (comment)
  (line_continuation)
] @comment.line
[
  "+"
  ".+"
  "-"
  ".*"
  "*"
  ".*"
  "/"
  "./"
  "\\"
  ".\\"
  "^"
  ".^"
  "'"
  ".'"
  "|"
  "&"
  "?"
  "@"
  "<"
  "<="
  ">"
  ">="
  "=="
  "~="
  "="
  "&&"
  "||"
  ":"
] @operator
