; From Mitos, under the Mozilla Public License 2.0, without comments.
(escaped) @constant.character.escape
[
  "#"
  (type)
] @special
[
  (sign)
  (fill)
  (align)
  (width)
] @operator
(count) @constant.numeric
(colon) @punctuation.delimiter
(identifier) @variable
((identifier) @constant
  (#match? @constant "^[A-Z_]+$"))
[
  "{"
  "}"
] @punctuation.special
