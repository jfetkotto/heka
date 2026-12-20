; From Mitos, under the Mozilla Public License 2.0, without comments.
([
  (line_comment)
  (doc_comment)
] @injection.content
  (#set! injection.language "comment"))
(heredoc
  (heredoc_lang) @injection.language
  (heredoc_content) @injection.content)
