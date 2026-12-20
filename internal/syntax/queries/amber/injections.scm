; From Mitos, under the Mozilla Public License 2.0, without comments.
((command_content) @injection.content
  (#set! injection.language "bash"))
((comment) @injection.content
  (#match? @injection.content "^///")
  (#set! injection.language "markdown")
  (#set! injection.combined))
((comment) @injection.content
  (#not-match? @injection.content "^///")
  (#set! injection.language "comment"))
