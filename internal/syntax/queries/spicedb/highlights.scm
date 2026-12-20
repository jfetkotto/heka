; From the grammar authzed, under its licence, with the names of scopes changed.
(nil) @constant.builtin
(stabby) @operator
(wildcard_literal) @operator
(wildcard_type) @type.builtin
[
  (caveat_literal)
  (definition_literal)
] @keyword
"import" @keyword.control.import
"as" @keyword
[
  (true)
  (false)
] @constant.builtin.boolean
[
  (hash_literal)
  (comment)
] @comment
[
  (plus_literal)
  (minus_literal)
  (amp_literal)
  (pipe_literal)
] @operator
(binary_expression
  operator: [
    "=="
    "!="
    "<"
    "<="
    ">"
    ">="
    "in"
    "&&"
    "||"
  ] @operator)
(definition name: (identifier) @function)
(caveat name: (identifier) @function)
(block
  (relation
    (relation_literal) @function.builtin
    relation_name: (identifier) @constant))
(block
  (permission
    (permission_literal) @variable.builtin
    param_name: (identifier) @type))
(rel_expression
  (identifier) @type)
(relation
  (rel_expression
    (hash_literal)
    .
    (identifier) @constant))
(perm_expression
  (identifier) @variable.other.member)
(call_expression
  function: (selector_expression
    operand: (identifier) @constant
    field: (field_identifier) @function.method))
(perm_expression
  (stabby) @operator
  .
  (identifier) @function)
[
  (raw_string_literal)
  (interpreted_string_literal)
] @string
(import_statement
  path: (_) @string
  alias: (identifier) @variable)
(parameter_declaration
  name: (identifier) @variable.parameter
  type: (_) @type)
(generic_type
  base_type: (identifier) @type)
[
  "any"
  "int"
  "uint"
  "bool"
  "string"
  "double"
  "bytes"
  "duration"
  "timestamp"
] @type.builtin
[
  (int_literal)
  (float_literal)
  (imaginary_literal)
] @constant.numeric
