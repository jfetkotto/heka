; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 2 patterns, for nodes that the grammar heka uses does not have.
(tag_name) @tag
(end_tag) @tag
(directive_name) @keyword
(attribute
  (attribute_name) @attribute
  [
    (attribute_value)
    (quoted_attribute_value)
  ]? @string)
(comment) @comment
[
  "<"
  ">"
  "</"
  "{{"
  "}}"
  "/>"
] @punctuation.bracket
"=" @punctuation.delimiter
