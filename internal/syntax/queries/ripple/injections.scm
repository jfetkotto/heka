; From Mitos, under the Mozilla Public License 2.0, without comments.
(style_element
  (raw_text) @injection.content
  (#set! injection.language "css"))
(template_substitution
  (expression) @injection.content
  (#set! injection.language "typescript"))
