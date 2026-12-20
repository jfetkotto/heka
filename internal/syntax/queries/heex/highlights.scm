; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  "<!"
  "<"
  "<%#"
  ">"
  "</"
  "/>"
  "<:"
  "</:"
] @punctuation.bracket
[
  "{"
  "}"
  "<%"
  "<%="
  "<%%="
  "%>"
] @keyword
"=" @operator
(doctype) @constant
[
  "<!--"
  "-->"
  "<%!--"
  "--%>"
  (comment)
] @comment
(tag_name) @tag
(slot_name) @string.special.symbol
(attribute_name) @attribute
[
  (attribute_value)
  (quoted_attribute_value)
] @string
(special_attribute_name) @keyword
(component_name
  [
    (module) @namespace
    (function) @function
    "." @punctuation.delimiter
  ])
(entity) @constant.character.escape
