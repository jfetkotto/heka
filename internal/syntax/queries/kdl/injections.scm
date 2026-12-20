; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 2 patterns, for nodes that the grammar heka uses does not have.
([
  (single_line_comment)
  (multi_line_comment)
] @injection.content
  (#set! injection.language "comment"))
