; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable
(discard) @comment.unused
(hole) @comment.unused
(module_comment) @comment.line.documentation
(statement_comment) @comment.line.documentation
(comment) @comment.line
(constant
  name: (identifier) @constant)
(module) @namespace
(import
  alias: (identifier) @namespace)
(remote_type_identifier
  module: (identifier) @namespace)
(remote_constructor_name
  module: (identifier) @namespace)
((field_access
  record: (identifier) @namespace
  field: (label) @function)
  (#is-not? local))
(unqualified_import
  (identifier) @function)
(unqualified_import
  "type"
  (type_identifier) @type)
(unqualified_import
  (type_identifier) @constructor)
(function
  name: (identifier) @function)
(external_function
  name: (identifier) @function)
(function_parameter
  name: (identifier) @variable.parameter)
((function_call
  function: (identifier) @function.call)
  (#is-not? local))
((binary_expression
  operator: "|>"
  right: (identifier) @function)
  (#is-not? local))
(label) @variable.other.member
(tuple_access
  index: (integer) @variable.other.member)
(attribute
  "@" @attribute
  name: (identifier) @attribute)
(attribute_value
  (identifier) @constant)
(type_hole) @comment.unused
(remote_type_identifier) @type
(type_identifier) @type
[
  (type_parameter)
  (type_var)
] @type.parameter
(constructor_name) @constructor
((constructor_name) @constant.builtin.boolean
  (#any-of? @constant.builtin.boolean "False" "True"))
((constructor_name) @constant.builtin
  (#any-of? @constant.builtin "Nil"))
((constructor_name) @type.enum.variant.builtin
  (#any-of? @type.enum.variant.builtin "Ok" "Error" "Some" "None"))
(string) @string
(escape_sequence) @constant.character.escape
((escape_sequence) @warning
  (#eq? @warning "\\e"))
(bit_array_segment_option) @function.builtin
(integer) @constant.numeric.integer
(float) @constant.numeric.float
((identifier) @error
  (#any-of? @error "auto" "delegate" "derive" "else" "implement" "macro" "test"))
[
  (visibility_modifier)
  (opacity_modifier)
  "as"
  "assert"
  "case"
  "const"
  "external"
  "fn"
  "if"
  "import"
  "let"
  "panic"
  "todo"
  "type"
  "use"
  "echo"
] @keyword
(binary_expression
  operator: _ @operator)
(boolean_negation
  "!" @operator)
(integer_negation
  "-" @operator)
[
  "->"
  "-"
  "="
  ".."
  "<-"
  "|"
] @operator
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
  "<<"
  ">>"
] @punctuation.bracket
(tuple_type
  "#" @punctuation.bracket)
(tuple
  "#" @punctuation.bracket)
(tuple_pattern
  "#" @punctuation.bracket)
[
  ","
  ":"
] @punctuation.delimiter
(import
  (module
    "/" @punctuation.delimiter))
"." @punctuation
(function_call
  (field_access
    (label) @function.call))
(binary_expression
  left: (_)
  "|>"
  right: (field_access
    record: (identifier)
    "."
    field: (label) @function))
