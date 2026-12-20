; From the grammar gitattributes, under its licence, with the names of scopes changed.
(dir_sep) @punctuation.delimiter
(range_notation) @string.special
(wildcard) @string.regexp
(range_negation) @operator
(character_class) @constant
(boolean_value) @constant.builtin.boolean
(string_value) @string
(macro_tag) @keyword
(comment) @comment
(quoted_pattern
  "\"" @punctuation.special)
(range_notation
  [ "[" "]" ] @punctuation.bracket)
(class_range "-" @operator)
[
  (ansi_c_escape)
  (escaped_char)
] @constant.character.escape
(attribute
  (attr_name) @variable.parameter)
(attribute
  (builtin_attr) @variable.builtin)
[
  (attr_reset)
  (attr_unset)
  (attr_set)
] @operator
(macro_def
  macro_name: (_) @variable.other.member)
[
  (pattern_negation)
  (redundant_escape)
  (trailing_slash)
  (ignored_value)
] @_error
