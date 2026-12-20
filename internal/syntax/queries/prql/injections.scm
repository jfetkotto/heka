; From Mitos, under the Mozilla Public License 2.0, without comments.
((s_string) @injection.content
  (#set! injection.language "sql"))
(from_text
  (keyword_from_text)
  (keyword_json)
  (literal) @injection.content
  (#set! injection.language "json"))
