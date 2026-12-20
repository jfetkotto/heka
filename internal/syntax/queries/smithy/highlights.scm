; From Mitos, under the Mozilla Public License 2.0, without comments.
(control_key) @keyword.directive
(namespace) @namespace
"use" @keyword.control.import
(primitive) @type.builtin
[
  "enum"
  "intEnum"
  "list"
  "map"
  "set"
] @type.builtin
(key_identifier) @variable.other.member
(shape_member
  (field) @variable.other.member)
(operation_field) @variable.other.member
(operation_error_field) @variable.other.member
(enum_member
  (enum_field) @type.enum)
(identifier) @type
(structure_resource
  (shape_id) @type)
(mixins
  (shape_id) @attribute)
(trait_statement
  (shape_id) @attribute)
[
  "@"
  "-"
  "="
  ":="
] @operator
[
  "namespace"
  "service"
  "structure"
  "operation"
  "union"
  "resource"
  "metadata"
  "apply"
  "for"
  "with"
] @keyword
(string) @string
(escape_sequence) @constant.character.escape
(number) @constant.numeric
(float) @constant.numeric.float
(boolean) @constant.builtin.boolean
(null) @constant.builtin
[
  "$"
  "#"
] @punctuation.special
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
  ":"
  "."
] @punctuation.delimiter
[
  (comment)
  (documentation_comment)
] @comment
