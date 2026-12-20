; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  "concept"
  "asset"
  "participant"
  "transaction"
  "event"
  "enum"
  "scalar"
  "map"
] @keyword.storage.type
[
  "namespace"
  "import"
  "from"
] @keyword.control.import
"extends" @keyword
"abstract" @keyword.storage.modifier
[
  "identified"
  "by"
] @keyword
"optional" @keyword.storage.modifier
[
  "concerto"
  "version"
] @keyword
"default" @keyword
[
  "regex"
  "range"
  "length"
] @keyword
"as" @keyword
[
  "String"
  "Boolean"
  "DateTime"
  "Integer"
  "Long"
  "Double"
] @type.builtin
(primitive_type) @type.builtin
(boolean_literal) @constant.builtin.boolean
(line_comment) @comment.line
(block_comment) @comment.block
(string_literal) @string
(escape_sequence) @constant.character.escape
(signed_integer) @constant.numeric
(signed_real) @constant.numeric
(signed_number) @constant.numeric
(regex_literal) @string.regexp
(decorator
  "@" @attribute
  name: (identifier) @attribute)
(namespace_path) @namespace
(import_path) @namespace
(uri) @string.special
(concerto_version
  (string_literal) @string.special)
(concept_declaration
  name: (type_identifier) @type)
(asset_declaration
  name: (type_identifier) @type)
(participant_declaration
  name: (type_identifier) @type)
(transaction_declaration
  name: (type_identifier) @type)
(event_declaration
  name: (type_identifier) @type)
(enum_declaration
  name: (type_identifier) @type)
(scalar_declaration
  name: (type_identifier) @type)
(map_declaration
  name: (type_identifier) @type)
(extends_clause
  (type_identifier) @type)
(object_field
  type: (type_identifier) @type)
(relationship_field
  type: (type_identifier) @type)
(map_key_type
  type: (type_identifier) @type)
(map_value_property
  type: (type_identifier) @type)
(map_value_relationship
  type: (type_identifier) @type)
(decorator_identifier_ref
  (type_identifier) @type)
(import_single
  type: (identifier) @type)
(type_list_item
  (identifier) @type)
(aliased_type
  original: (identifier) @type
  alias: (identifier) @type)
(string_field
  name: (identifier) @variable.other.member)
(boolean_field
  name: (identifier) @variable.other.member)
(datetime_field
  name: (identifier) @variable.other.member)
(integer_field
  name: (identifier) @variable.other.member)
(long_field
  name: (identifier) @variable.other.member)
(double_field
  name: (identifier) @variable.other.member)
(object_field
  name: (identifier) @variable.other.member)
(relationship_field
  name: (identifier) @variable.other.member)
(enum_property
  name: (identifier) @variable.other.member)
(identified_by
  field: (identifier) @variable.other.member)
"-->" @operator
"o" @punctuation.special
(array_indicator) @punctuation.bracket
"*" @operator
"{" @punctuation.bracket
"}" @punctuation.bracket
"(" @punctuation.bracket
")" @punctuation.bracket
"[" @punctuation.bracket
"]" @punctuation.bracket
"," @punctuation.delimiter
"." @punctuation.delimiter
"=" @operator
