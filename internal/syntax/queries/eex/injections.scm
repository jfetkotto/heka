; From Mitos, under the Mozilla Public License 2.0, without comments.
((directive
  (expression) @injection.content)
  (#set! injection.language "elixir"))
((partial_expression) @injection.content
  (#set! injection.language "elixir")
  (#set! injection.include-children)
  (#set! injection.combined))
