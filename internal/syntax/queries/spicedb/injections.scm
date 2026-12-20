; From Mitos, under the Mozilla Public License 2.0, without comments.
((comment) @injection.content
  (#set! injection.language "comment"))
((caveat_expr) @injection.content
  (#set! injection.language "cel")
  (#set! injection.include-children))
