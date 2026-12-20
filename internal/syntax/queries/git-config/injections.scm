; From Mitos, under the Mozilla Public License 2.0, without comments.
((comment) @injection.content
  (#set! injection.language "comment"))
(variable
  (name) @_var
  (#any-of? @_var "xfuncname" "wordRegex")
  value: (string) @injection.content
  (#set! injection.language "regex"))
((section_header
  (section_name) @_section)
  (#eq? @_section "alias")
  (variable
    (name)
    value: (string) @injection.content
    (#match? @injection.content "(?s)(^\"!.*\"$)|(^!)")
    (#set! injection.language "bash")))
(variable
  (name) @_var
  (#eq? @_var "helper")
  value: (string) @injection.content
  (#match? @injection.content "(?s)(^\"!.*\"$)|(^!)")
  (#set! injection.language "bash"))
