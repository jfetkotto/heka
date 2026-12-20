; From Mitos, under the Mozilla Public License 2.0, without comments.
((directive
  [
    (partial_expression_value)
    (ending_expression_value)
  ] @injection.content)
  (#set! injection.language "elixir")
  (#set! injection.include-children)
  (#set! injection.combined))
((directive
  (expression_value) @injection.content)
  (#set! injection.language "elixir"))
((expression
  (expression_value) @injection.content)
  (#set! injection.language "elixir"))
((comment) @injection.content
  (#set! injection.language "comment"))
