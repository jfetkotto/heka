; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 2 patterns, for nodes that the grammar heka uses does not have.
(comment) @comment
[
  (tag_name)
  (nesting_selector)
  (universal_selector)
] @tag
[
  "~"
  ">"
  "+"
  "-"
  "*"
  "/"
  "="
  "^="
  "|="
  "~="
  "$="
  "*="
  ">="
  "<="
] @operator
[
  "and"
  "not"
  "only"
  "or"
] @keyword.operator
(attribute_selector
  (plain_value) @string)
(property_name) @variable.other.member
(plain_value) @string
((property_name) @variable
  (#match? @variable "^--"))
((plain_value) @variable
  (#match? @variable "^--"))
(class_name) @label
(feature_name) @variable.other.member
(function_name) @function
(id_name) @label
(namespace_name) @namespace
(identifier) @variable
(variable) @variable
(attribute_name) @attribute
(pseudo_element_selector
  (tag_name) @attribute)
(pseudo_class_selector
  (class_name) @attribute)
["@charset" "@import" "@keyframes" "@media" "@namespace" "@supports" (at_keyword) (keyword_query) (keyframes_name) (unit)] @keyword
[
  "#"
  "."
] @punctuation
(string_value) @string
(color_value
  "#" @string.special)
(color_value) @string.special
(integer_value) @constant.numeric.integer
(float_value) @constant.numeric.float
[
  ")"
  "("
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
[
  ","
  ";"
  ":"
  "::"
] @punctuation.delimiter
(arguments
  (variable) @variable.parameter)
(import_statement
  (identifier) @function)
