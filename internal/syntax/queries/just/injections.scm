; From Mitos, under the Mozilla Public License 2.0, without comments.
((comment) @injection.content
  (#set! injection.language "comment"))
((regex
  (_) @injection.content)
  (#set! injection.language "regex"))
(attribute_named_parameter
  name: (identifier) @_name
  value: (expression
    (value
      (string) @injection.content
      (#set! injection.language "regex")))
  (#match? @_name "^pattern$"))
(recipe_body
  !shebang
  (recipe_line) @injection.content
  (#set! injection.language "bash")
  (#set! injection.combined))
(external_command
  (content) @injection.content
  (#set! injection.language "bash"))
(file
  (setting
    "shell"
    ":="
    "["
    .
    (string) @_langstr
    (#match? @_langstr ".*(powershell|pwsh|cmd).*")
    (#set! injection.language "powershell"))
  [
    (recipe
      (recipe_body
        !shebang
        (recipe_line) @injection.content
        (#set! injection.combined)))
    (assignment
      (expression
        (value
          (external_command
            (content) @injection.content))))
  ])
(file
  (setting
    "shell"
    ":="
    "["
    .
    (string) @injection.language
    (#not-match? @injection.language ".*(powershell|pwsh|cmd).*"))
  [
    (recipe
      (recipe_body
        !shebang
        (recipe_line) @injection.content
        (#set! injection.combined)))
    (assignment
      (expression
        (value
          (external_command
            (content) @injection.content))))
  ])
(recipe_body
  (shebang_line) @injection.shebang
  (recipe_line) @injection.content
  (#set! injection.combined))
