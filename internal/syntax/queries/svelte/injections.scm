; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 2 patterns, for nodes that the grammar heka uses does not have.
((comment) @injection.content
  (#set! injection.language "comment"))
(attribute
  (attribute_name) @_attr
  (#eq? @_attr "pattern")
  (quoted_attribute_value
    (attribute_value) @injection.content)
  (#set! injection.language "regex"))
(attribute
  (attribute_name) @_attr
  (#eq? @_attr "onclick")
  (quoted_attribute_value
    (attribute_value) @injection.content)
  (#set! injection.language "javascript"))
