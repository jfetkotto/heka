; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable
(operator_identifier) @operator
((identifier) @variable.builtin
  (#match? @variable.builtin "^this$"))
(interpolation) @none
((identifier) @constant
  (#match? @constant "^[A-Z]"))
(type_identifier) @type
(colon_argument
  lambda_start: (type_parameters
    name: (identifier) @type.parameter))
(class_definition
  name: (identifier) @type)
(object_definition
  name: (identifier) @type)
(trait_definition
  name: (identifier) @type)
(type_definition
  name: (type_identifier) @type)
(full_enum_case
  name: (identifier) @type)
(simple_enum_case
  name: (identifier) @type)
(val_definition
  pattern: (identifier) @variable)
(var_definition
  pattern: (identifier) @variable)
(val_declaration
  name: (identifier) @variable)
(var_declaration
  name: (identifier) @variable)
(function_declaration
  name: (identifier) @function.method.declaration)
(function_definition
  name: (identifier) @function.method.definition)
(import_declaration
  path: (identifier) @namespace)
(stable_identifier
  (identifier) @namespace)
((import_declaration
  path: (identifier) @type)
  (#match? @type "^[A-Z]"))
((stable_identifier
  (identifier) @type)
  (#match? @type "^[A-Z]"))
(export_declaration
  path: (identifier) @namespace)
(stable_identifier
  (identifier) @namespace)
((export_declaration
  path: (identifier) @type)
  (#match? @type "^[A-Z]"))
((stable_identifier
  (identifier) @type)
  (#match? @type "^[A-Z]"))
((namespace_selectors
  (identifier) @type)
  (#match? @type "^[A-Z]"))
(field_expression
  field: (identifier) @variable.other.member)
(field_expression
  value: (identifier) @type
  (#match? @type "^[A-Z]"))
(call_expression
  function: (identifier) @function.call)
(call_expression
  function: (operator_identifier) @function.call)
(call_expression
  function: (field_expression
    field: (identifier) @function.method.call))
(call_expression
  function: (field_expression
    field: (operator_identifier) @function.method.call))
((call_expression
  function: (identifier) @variable.other.member)
  (#match? @variable.other.member "^[A-Z]"))
(generic_function
  function: (identifier) @function.reference)
(interpolated_string_expression
  interpolator: (identifier) @function)
((identifier) @function.builtin
  (#match? @function.builtin "^super$"))
(function_definition
  name: (identifier) @function.definition)
(function_definition
  name: (operator_identifier) @function.definition)
(parameter
  name: (identifier) @variable.parameter)
(binding
  name: (identifier) @variable.parameter)
(infix_expression
  operator: (identifier) @operator)
(infix_expression
  operator: (operator_identifier) @operator)
(infix_type
  operator: (operator_identifier) @operator)
(infix_type
  operator: (operator_identifier) @operator)
(boolean_literal) @constant.builtin.boolean
(integer_literal) @constant.numeric.integer
(floating_point_literal) @constant.numeric.float
[
  (string)
  (character_literal)
  (interpolated_string_expression)
] @string
(interpolation
  "$" @punctuation.special)
(annotation) @attribute
[
  (opaque_modifier)
  (infix_modifier)
  (transparent_modifier)
  (open_modifier)
  (tracked_modifier)
  (into_modifier)
  (consume_modifier)
  (erased_modifier)
  (update_modifier)
  "abstract"
  "final"
  "implicit"
  "lazy"
  "override"
  "private"
  "protected"
  "sealed"
] @keyword.storage.modifier
[
  "class"
  "enum"
  "extension"
  "given"
  "object"
  "package"
  "trait"
  "type"
  "val"
  "var"
] @keyword.storage.type
[
  "as"
  "derives"
  (end_marker)
  "extends"
  "forSome"
  "using"
  "uses"
  "with"
] @keyword
(null_literal) @constant.builtin
(wildcard) @keyword
"new" @keyword.operator
[
  "case"
  "catch"
  "else"
  "finally"
  "if"
  "match"
  "then"
  "throw"
  "try"
] @keyword.control.conditional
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
] @punctuation.delimiter
[
  "do"
  "for"
  "while"
  "yield"
] @keyword.control.repeat
"def" @keyword.function
[
  "=>"
  "<-"
  "@"
] @keyword.operator
"import" @keyword.control.import
"export" @keyword.control.import
"return" @keyword.control.return
[
  (comment)
  (block_comment)
] @comment
(case_block
  (case_clause
    "case" @keyword.control.conditional))
(xml_name) @tag
(xml_attribute
  key: (xml_name) @attribute)
(xml_string) @string
(xml_comment) @comment
(xml_cdata) @string
(xml_processing_instruction) @keyword.directive
(capture_variable) @operator
(xml_element
  [
    "<"
    ">"
    "</"
    "/>"
  ] @punctuation.bracket)
(xml_pattern
  [
    "<"
    ">"
    "</"
    "/>"
  ] @punctuation.bracket)
(call_expression
  function: (generic_function
    function: (identifier) @function.call))
