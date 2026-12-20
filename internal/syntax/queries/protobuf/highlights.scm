; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 2 patterns, for nodes that the grammar heka uses does not have.
[
  "syntax"
  "edition"
  "package"
  "option"
  "import"
  "service"
  "rpc"
  "returns"
  "message"
  "map"
  "enum"
  "oneof"
  "repeated"
  "optional"
  "required"
  "reserved"
  "to"
  "stream"
  "extend"
] @keyword
[
  (key_type)
  (type)
  (message_or_enum_type)
] @type.builtin
[
  (enum_name)
  (message_name)
  (service_name)
  (rpc_name)
] @type
(full_ident) @namespace
(int_lit) @constant.numeric.integer
(float_lit) @constant.numeric.float
(bool) @constant.builtin.boolean
(string) @string
(block_lit) @constant
(comment) @comment
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
"=" @operator
";" @punctuation.delimiter
