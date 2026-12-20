; From Mitos, under the Mozilla Public License 2.0, without comments.
(line_comment) @comment.line
(doc_comment) @comment.line.documentation
(escape_sequence) @constant.character.escape
(bare_scalar) @string
(quoted_scalar) @string
(raw_scalar) @string
(heredoc) @string
(heredoc_lang) @label
(unit) @constant.builtin
(tag) @constant.builtin
(attribute
  key: (bare_scalar) @variable.other.member
  ">" @keyword)
(entry
  key: (expr
    payload: (scalar
      (_) @variable.other.member)))
(sequence
  (expr
    payload: (scalar
      (_) @string)))
[
  "{"
  "}"
  "("
  ")"
] @punctuation.bracket
"," @punctuation.delimiter
