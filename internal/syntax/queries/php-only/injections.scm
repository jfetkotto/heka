; From Mitos, under the Mozilla Public License 2.0.
((comment) @injection.content
  (#set! injection.language "comment"))

(heredoc
  (heredoc_body) @injection.content
  (heredoc_end) @injection.language)

(nowdoc
  (nowdoc_body) @injection.content
  (heredoc_end) @injection.language)
