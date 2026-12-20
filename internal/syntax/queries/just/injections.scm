; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 6 patterns, for nodes that the grammar heka uses does not have.
((comment) @injection.content
  (#set! injection.language "comment"))
(recipe_body
  !shebang
  (recipe_line) @injection.content
  (#set! injection.language "bash")
  (#set! injection.combined))
