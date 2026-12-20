; From Mitos, under the Mozilla Public License 2.0, without comments.
((setting
  key: (key) @key
  (#match? @key "^script$|-script$|^script-")
  value: (_
    (string_content) @injection.content))
  (#set! "injection.language" "bash"))
((task_section
  (sub_section_2
    name: (_) @section_name
    (#eq? @section_name "environment")
    (setting) @injection.content))
  (#set! "injection.language" "bash")
  (#set! injection.combined)
  (#set! injection.include-children))
