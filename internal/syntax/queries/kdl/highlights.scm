; From the grammar kdl, under its licence, with the names of scopes changed.
(type) @type
(annotation_type) @type.builtin
(identifier) @variable
(string) @string
(escape) @constant.character.escape
(number) @constant.numeric
(boolean) @constant.builtin.boolean
(node (identifier) @type)
(prop (identifier) @variable.other.member)
[
 "="
 "+"
 "-"
] @operator
(number (decimal) @constant.numeric.float)
(number (exponent) @constant.numeric.float)
"null" @constant.builtin
["{" "}"] @punctuation.bracket
["(" ")"] @punctuation.bracket
[
  ";"
] @punctuation.delimiter
[
  (single_line_comment)
  (multi_line_comment)
] @comment @_spell
(node (node_comment) (#set! "priority" 105)) @comment
(node (node_field (node_field_comment) (#set! "priority" 105)) @comment)
(node_children (node_children_comment) (#set! "priority" 105)) @comment
