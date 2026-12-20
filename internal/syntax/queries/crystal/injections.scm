; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 2 patterns, for nodes that the grammar heka uses does not have.
((comment) @injection.content
  (#set! injection.language "comment"))
((heredoc_body
  .
  [(interpolation)]+
  .
  (heredoc_end) @_end .)
  (#eq? @_end "SQL")
  (#set! injection.language "sql"))
((heredoc_body
  .
  [(interpolation)]+
  .
  (heredoc_end) @_end .)
  (#eq? @_end "HTML")
  (#set! injection.language "html"))
