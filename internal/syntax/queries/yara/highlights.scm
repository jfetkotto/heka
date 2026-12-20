; From Mitos, under the Mozilla Public License 2.0, without comments.
(comment) @comment
[
  "global"
  "import"
  "private"
] @constant.builtin
"rule" @function
[
  "meta"
  "strings"
  "condition"
] @attribute
[
  "matches"
  "contains"
  "icontains"
  "imatches"
  "startswith"
  "istartswith"
  "endswith"
  "iendswith"
  "and"
  "or"
  "not"
  "=="
  "!="
  "<"
  ">"
  ">="
  "<="
  "of"
  "for"
  "all"
  "any"
  "none"
  "in"
] @string.special
[
  "wide"
  "ascii"
  "nocase"
  "fullword"
  "xor"
  "base64"
  "base64wide"
] @keyword.storage.modifier
(integer_literal) @constant.numeric
(size_unit) @constant.numeric
(double_quoted_string) @string
(single_quoted_string) @string
(escape_sequence) @constant.character.escape
(hex_string) @string.special
(hex_byte) @constant.numeric
(hex_wildcard) @constant.builtin
(hex_jump) @constant.numeric
(regex_string) @string.regexp
(pattern) @string.regexp
[
  "true"
  "false"
] @constant.builtin.boolean
[
  "them"
  "all"
  "any"
  "none"
] @keyword.operator
"$" @string.special.symbol
(identifier) @string
(string_identifier) @string.special.symbol
[
  (filesize_keyword)
  (entrypoint_keyword)
] @constant.builtin
(tag_list
  [
    (identifier)
    (tag)
  ] @tag)
[
  "="
  ":"
  "{"
  "}"
  "["
  "]"
  "("
  ")"
  "#"
  "@"
  ".."
  "|"
  ","
  "!"
  "/"
  "\""
  "'"
  "*"
] @string.special.symbol
(rule_definition
  name: (identifier) @string.special)
(meta_definition
  key: (identifier) @string.special)
