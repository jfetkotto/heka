; From Mitos, under the Mozilla Public License 2.0, without comments.
(node
  name: (identifier) @_section_name
  (#any-of? @_section_name "window-rule" "layer-rule")
  children: (_
    (node
      name: (identifier) @_node_name
      (#any-of? @_node_name "match" "exclude")
      (_
        property: (_
          key: (identifier) @_prop_name
          (#any-of? @_prop_name "app-id" "title" "namespace")
          value: (_
            value: (_
              (string_fragment) @injection.content
              (#set! injection.language "regex"))))))))
([
  (single_line_comment)
  (multi_line_comment)
] @injection.content
  (#set! injection.language "comment"))
