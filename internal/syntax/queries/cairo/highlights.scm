; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 23 patterns, for nodes that the grammar heka uses does not have.
(type_identifier) @type
(identifier) @variable
(field_identifier) @variable.other.member
(scoped_identifier
  path: (identifier)? @namespace
  name: (identifier) @namespace)
(scoped_type_identifier
  path: (identifier) @namespace)
(type_parameters
  (type_identifier) @type.parameter)
(constrained_type_parameter
  left: (type_identifier) @type.parameter)
(primitive_type) @type.builtin
(enum_variant
  (identifier) @type.enum.variant)
(field_initializer
  (field_identifier) @variable.other.member)
(shorthand_field_initializer
  (identifier) @variable.other.member)
(shorthand_field_identifier) @variable.other.member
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
"in" @keyword.control
[
  "match"
  "if"
  "else"
] @keyword.control.conditional
[
  "while"
  "loop"
] @keyword.control.repeat
[
  "break"
  "continue"
  "return"
] @keyword.control.return
"use" @keyword.control.import
(mod_item
  "mod" @keyword.control.import
  !body)
(use_as_clause
  "as" @keyword.control.import)
["as" "pub" "mod" "impl" "trait" "of" "default"] @keyword
[
  "struct"
  "enum"
  "type"
] @keyword.storage.type
"let" @keyword.storage
"fn" @keyword.function
"const" @keyword.storage.modifier
(struct_expression
  name: (type_identifier) @constructor)
(struct_pattern
  type: [
    (type_identifier) @constructor
    (scoped_type_identifier
      name: (type_identifier) @constructor)
  ])
(match_pattern
  (identifier) @constructor
  (#match? @constructor "^[A-Z]"))
((identifier) @constant
  (#match? @constant "^[A-Z][A-Z\\d_]*$"))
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
((identifier) @type
  (#match? @type "^[A-Z]"))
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
    (identifier) @function.reference
    (scoped_identifier
      name: (identifier) @function.reference)
    (field_expression
      field: (field_identifier) @function.method.reference)
  ])
[
  "*"
  "->"
  "=>"
  "<="
  "="
  "=="
  "!"
  "!="
  "%"
  "%="
  "@"
  "&&"
  "|"
  "||"
  "^"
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
] @operator
(use_declaration
  argument: (identifier) @namespace)
(mod_item
  name: (identifier) @namespace)
(scoped_use_list
  path: (identifier)? @namespace)
(use_list
  (identifier) @namespace)
(use_as_clause
  path: (identifier)? @namespace
  alias: (identifier) @namespace)
"?" @special
"macro" @keyword.function
(call_expression
  function: [
    ((identifier) @constructor
      (#match? @constructor "^[A-Z]"))
    (scoped_identifier
      name: ((identifier) @constructor
        (#match? @constructor "^[A-Z]")))
  ])
(call_expression
  function: (generic_function
    function: [
      (identifier) @function.call
      (scoped_identifier
        name: (identifier) @function.call)
      (field_expression
        field: (field_identifier) @function.method.call)
    ]))
