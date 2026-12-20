; From Mitos, under the Mozilla Public License 2.0, without comments.
((comment_statement) @injection.content
  (#set! injection.language "comment"))
((script_element
  (raw_text) @injection.content)
  (#set! injection.language "javascript"))
((style_element
  (raw_text) @injection.content)
  (#set! injection.language "css"))
