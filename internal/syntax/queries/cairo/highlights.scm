; From Mitos, under the Mozilla Public License 2.0, without comments.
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
(boolean_literal) @constant.builtin.boolean
(numeric_literal) @constant.numeric.integer
[
  (string_literal)
  (shortstring_literal)
] @string
(line_comment) @comment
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
[
  (crate)
  (super)
  "as"
  "pub"
  "mod"
  (extern)
  (nopanic)
  "impl"
  "trait"
  "of"
  "default"
] @keyword
[
  "struct"
  "enum"
  "type"
] @keyword.storage.type
"let" @keyword.storage
"fn" @keyword.function
(mutable_specifier) @keyword.storage.modifier.mut
(ref_specifier) @keyword.storage.modifier.ref
(snapshot_type
  "@" @keyword.storage.modifier.ref)
"const" @keyword.storage.modifier
(struct_expression
  name: (type_identifier) @constructor)
(tuple_enum_pattern
  type: [
    (identifier) @constructor
    (scoped_identifier
      name: (identifier) @constructor)
  ])
(struct_pattern
  type: [
    (type_identifier) @constructor
    (scoped_type_identifier
      name: (type_identifier) @constructor)
  ])
(match_pattern
  (identifier) @constructor
  (#match? @constructor "^[A-Z]"))
(or_pattern
  (identifier) @constructor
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
(function_item
  (function
    name: (identifier) @function.definition))
(function_signature_item
  (function
    name: (identifier) @function.declaration))
(external_function_item
  (function
    name: (identifier) @function))
(attribute
  (identifier) @special
  arguments: (token_tree
    (identifier) @type)
  (#eq? @special "derive"))
(attribute
  (identifier) @function.macro)
(attribute
  [
    (identifier) @function.macro
    (scoped_identifier
      name: (identifier) @function.macro)
  ]
  (token_tree
    (identifier) @function.macro)?)
(inner_attribute_item) @attribute
(macro_invocation
  macro: [
    (identifier) @function.macro.call
    (scoped_identifier
      name: (identifier) @function.macro.call)
  ]
  "!" @function.macro.call)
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
"?" @special
(macro_declaration
  name: (identifier) @function.macro.definition)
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
