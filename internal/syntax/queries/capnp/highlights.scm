; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  (unique_id)
  (top_level_annotation_body)
] @keyword.directive
[
  "import"
  "$import"
  "embed"
  "using"
] @keyword.control.import
(import_path) @string
[
  (primitive_type)
  "List"
] @type.builtin
(type_definition) @type
(field_version) @label
(annotation_definition_identifier) @function.method
(method_identifier) @function.method
(field_identifier) @variable.other.member
(property) @label
(param_identifier) @variable.parameter
(return_identifier) @variable.parameter
(const_identifier) @variable
(local_const) @constant
(enum_member) @type.enum.variant
(void) @constant.builtin
(enum_identifier) @type.enum
(extend_type) @type
(type_identifier) @type
(annotation_identifier) @attribute
(attribute) @attribute
[
  "="
] @operator
[
  "annotation"
  "enum"
  "group"
  "interface"
  "struct"
  "union"
] @keyword.storage.type
"extends" @keyword
[
  "namespace"
  (annotation_target)
] @special
[
  (string)
  (concatenated_string)
  (block_text)
  (namespace)
] @string
(escape_sequence) @constant.character.escape
(data_string) @string.special
(number) @constant.numeric.integer
(float) @constant.numeric.float
(boolean) @constant.builtin.boolean
"const" @keyword.storage.modifier
[
  "*"
  "$"
  ":"
] @string.special.symbol
[
  "{"
  "}"
] @punctuation.bracket
[
  "("
  ")"
] @punctuation.bracket
[
  "["
  "]"
] @punctuation.bracket
[
  ","
  ";"
  "->"
] @punctuation.delimiter
(data_hex) @constant
(comment) @comment.line
