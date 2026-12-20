; From Mitos, under the Mozilla Public License 2.0, without comments.
(case_name) @attribute
[
  (singleline_comment)
  (rule_descr)
] @comment.line
(multiline_comment) @comment.block
(rule
  name: (identifier) @function.method)
((identifier) @function.builtin
  (#any-of? @function.builtin
    "any" "alnum" "end" "digit" "hexDigit" "letter" "space" "lower" "upper" "caseInsensitive"
    "listOf" "nonemptyListOf" "emptyListOf" "applySyntactic")
  (#is-not? local))
((identifier) @function.builtin
  (#any-of? @function.builtin "ListOf" "NonemptyListOf" "EmptyListOf")
  (#is-not? local))
(term
  base: (identifier) @function.method)
(escape_char) @constant.character.escape
[
  (terminal_string)
  (one_char_terminal)
] @string
(super_grammar
  name: (identifier) @type)
(grammar
  name: (identifier) @type)
[
  (define)
  (override)
  (extend)
  (lookahead)
  (negative_lookahead)
  (lexification)
  (zero_or_more)
  (one_or_more)
  (zero_or_one)
  (super_splice)
  "<:"
  ".."
  "|"
] @operator
[
  "<"
  ">"
  "{"
  "}"
] @punctuation.bracket
(alt
  "(" @punctuation.bracket
  ")" @punctuation.bracket)
"," @punctuation.delimiter
(formals
  (identifier) @variable.parameter)
