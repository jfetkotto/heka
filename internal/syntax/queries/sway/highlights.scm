; From Mitos, under the Mozilla Public License 2.0, without comments.
"?" @special
(type_identifier) @type
(identifier) @variable
(field_identifier) @variable.other.member
[
  "*"
  "'"
  "->"
  "=>"
  "<="
  "="
  "=="
  "!"
  "!="
  "%"
  "%="
  "&"
  "&="
  "&&"
  "|"
  "|="
  "||"
  "^"
  "^="
  "*"
  "*="
  "-"
  "-="
  "+"
  "+="
  "/"
  "/="
  ">"
  "<"
  ">="
  ">>"
  "<<"
  ">>="
  "<<="
  "@"
  ".."
  "..="
  "'"
] @operator
(use_declaration
  argument: (identifier) @namespace)
(use_wildcard
  (identifier) @namespace)
(mod_item
  name: (identifier) @namespace)
(scoped_use_list
  path: (identifier)? @namespace)
(use_list
  (identifier) @namespace)
(use_as_clause
  path: (identifier)? @namespace
  alias: (identifier) @namespace)
(scoped_identifier
  path: (identifier)? @namespace
  name: (identifier) @namespace)
(scoped_type_identifier
  path: (identifier) @namespace)
(escape_sequence) @constant.character.escape
(primitive_type) @type.builtin
(boolean_literal) @constant.builtin.boolean
(integer_literal) @constant.numeric.integer
(float_literal) @constant.numeric.float
(char_literal) @constant.character
[
  (string_literal)
  (raw_string_literal)
] @string
[
  (line_comment)
  (block_comment)
] @comment
(self) @variable.builtin
(enum_variant
  (identifier) @type.enum.variant)
(field_initializer
  (field_identifier) @variable.other.member)
(shorthand_field_initializer
  (identifier) @variable.other.member)
(shorthand_field_identifier) @variable.other.member
(loop_label
  "'" @label
  (identifier) @label)
[
  "::"
  "."
  ";"
  ","
] @punctuation.delimiter
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
  "#"
] @punctuation.bracket
(type_arguments
  [
    "<"
    ">"
  ] @punctuation.bracket)
(type_parameters
  [
    "<"
    ">"
  ] @punctuation.bracket)
(closure_parameters
  "|" @punctuation.bracket)
(let_declaration
  pattern: [
    (identifier) @variable
    (tuple_pattern
      (identifier) @variable)
  ])
(_
  value: (field_expression
    value: (identifier)? @variable
    field: (field_identifier) @variable.other.member))
(parameter
  pattern: (identifier) @variable.parameter)
(closure_parameters
  (identifier) @variable.parameter)
(for_expression
  "for" @keyword.control.repeat)
((identifier) @keyword.control
  (#match? @keyword.control "^yield$"))
"in" @keyword.control
[
  "match"
  "if"
  "else"
] @keyword.control.conditional
"while" @keyword.control.repeat
[
  "break"
  "continue"
  "return"
] @keyword.control.return
[
  "contract"
  "script"
  "predicate"
  "library"
] @keyword
"use" @keyword.control.import
(mod_item
  "mod" @keyword.control.import)
(use_as_clause
  "as" @keyword.control.import)
(type_cast_expression
  "as" @keyword.operator)
[
  "as"
  "pub"
  "abi"
  "impl"
  "where"
  "trait"
  "for"
] @keyword
[
  "struct"
  "enum"
  "storage"
  "configurable"
  "type"
] @keyword.storage.type
"let" @keyword.storage
"fn" @keyword.function
"abi" @keyword.function
(mutable_specifier) @keyword.storage.modifier
(reference_type
  "&" @keyword.storage.modifier)
(self_parameter
  "&" @keyword.storage.modifier)
[
  "const"
  "ref"
  "deref"
  "move"
] @keyword.storage.modifier
((identifier) @type
  (#match? @type "^[A-Z]"))
((identifier) @constant
  (#match? @constant "^[A-Z][A-Z\\d_]*$"))
(call_expression
  function: [
    ((identifier) @constructor
      (#match? @constructor "^[A-Z]"))
    (scoped_identifier
      name: ((identifier) @constructor
        (#match? @constructor "^[A-Z]")))
  ])
(field_expression
  value: (scoped_identifier
    path: [
      (identifier) @type
      (scoped_identifier
        name: (identifier) @type)
    ]
    name: (identifier) @constructor
    (#match? @type "^[A-Z]")
    (#match? @constructor "^[A-Z]")))
(call_expression
  function: [
    (identifier) @function.call
    (scoped_identifier
      name: (identifier) @function.call)
    (field_expression
      field: (field_identifier) @function.method.call)
  ])
(generic_function
  function: [
    (identifier) @function.call
    (scoped_identifier
      name: (identifier) @function.call)
    (field_expression
      field: (field_identifier) @function.method.call)
  ])
(function_item
  name: (identifier) @function.definition)
(function_signature_item
  name: (identifier) @function.declaration)
