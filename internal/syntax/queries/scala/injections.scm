; From Mitos, under the Mozilla Public License 2.0, without comments.
([
  (comment)
  (block_comment)
] @injection.content
  (#set! injection.language "comment"))
(interpolated_string_expression
  interpolator: ((identifier) @interpolator
    (#any-of? @interpolator "fr" "infix" "sql" "sqlu"))
  (interpolated_string) @injection.content
  (#set! injection.language "sql"))
