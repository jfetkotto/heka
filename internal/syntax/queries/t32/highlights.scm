; From Mitos, under the Mozilla Public License 2.0, without comments.
(hll_comma_expression
  "," @operator)
(hll_conditional_expression
  [
    "?"
    ":"
  ] @operator)
[
  "enum"
  "struct"
  "union"
] @keyword.storage.type
"sizeof" @keyword.operator
[
  "const"
  "volatile"
] @keyword.storage.modifier
[
  "="
  "^^"
  "||"
  "&&"
  "+"
  "-"
  "*"
  "/"
  "%"
  "|"
  "^"
  "=="
  "!="
  ">"
  ">="
  "<="
  "<"
  "<<"
  ">>"
  ".."
  "--"
  "++"
  "+"
  "-"
  "~"
  "!"
  "&"
  "->"
  "*"
  "-="
  "+="
  "*="
  "/="
  "%="
  "|="
  "&="
  "^="
  ">>="
  "<<="
  "--"
  "++"
] @operator
[
  "("
  ")"
  "{"
  "}"
  "["
  "]"
] @punctuation.bracket
[
  ","
  "."
] @punctuation.delimiter
(identifier) @variable
(hll_field_identifier) @variable.other.member
(access_class) @constant.builtin
[
  (address)
  (bitmask)
  (file_handle)
  (integer)
  (hll_number_literal)
] @constant.numeric.integer
[
  (float)
  (frequency)
  (percentage)
  (time)
] @constant.numeric.float
[
  (string)
  (hll_string_literal)
] @string
(hll_escape_sequence) @constant.character.escape
(path) @string.special.path
(symbol) @string.special.symbol
[
  (character)
  (hll_char_literal)
] @constant.character
[
  (hll_type_identifier)
  (hll_type_descriptor)
] @type
(hll_type_qualifier) @keyword.storage.modifier
(hll_primitive_type) @type.builtin
(hll_call_expression
  function: (hll_field_expression
    field: (hll_field_identifier) @function))
(hll_call_expression
  function: (identifier) @function)
(subroutine_call_expression
  command: (identifier) @keyword
  subroutine: (identifier) @function)
(subroutine_block
  command: (identifier) @keyword
  subroutine: (identifier) @function)
(labeled_expression
  label: (identifier) @function
  (block))
(macro) @variable.builtin
(parameter_declaration
  command: (identifier) @keyword
  (identifier)? @constant.builtin)
(parameter_declaration
  macro: (macro) @variable.parameter)
(macro_text_expansion) @variable.builtin
((command_expression
  command: (identifier) @keyword
  arguments: (argument_list
    .
    (identifier) @label))
  (#match? @keyword "^[gG][oO][tT][oO]$"))
(labeled_expression
  label: (identifier) @label)
(option_expression
  (identifier) @constant.builtin)
(format_expression
  (identifier) @constant.builtin)
((argument_list
  (identifier) @constant.builtin)
  (#match? @constant.builtin "^[%/][a-zA-Z][a-zA-Z0-9.]*$"))
(argument_list
  (identifier) @constant.builtin)
(command_expression
  command: (identifier) @keyword)
(macro_definition
  command: (identifier) @keyword)
(call_expression
  function: (identifier) @function.builtin.call)
((command_expression
  command: (identifier) @keyword.control.return)
  (#match? @keyword.control.return "^[eE][nN][dD]([dD][oO])?$"))
((command_expression
  command: (identifier) @keyword.control.return)
  (#match? @keyword.control.return "^[rR][eE][tT][uU][rR][nN]$"))
(if_block
  command: (identifier) @keyword.control.conditional)
(elif_block
  command: (identifier) @keyword.control.conditional)
(else_block
  command: (identifier) @keyword.control.conditional)
(while_block
  command: (identifier) @keyword.control.repeat)
(repeat_block
  command: (identifier) @keyword.control.repeat)
(comment) @comment
