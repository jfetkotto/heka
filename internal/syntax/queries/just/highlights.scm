; From the grammar just, under its licence, with the names of scopes changed.
(boolean) @constant.builtin.boolean
(escape_sequence) @constant.character.escape
(shebang) @keyword.directive
(numeric_error) @_error
[
  "export"
  "import"
] @keyword.control.import
"mod" @namespace
[
  "alias"
  "set"
  "shell"
] @keyword
[
  "if"
  "else"
] @keyword.control.conditional
(value
  (identifier) @variable)
(alias
  left: (identifier) @variable)
(assignment
  left: (identifier) @variable)
(recipe_header
  name: (identifier) @function)
(dependency
  name: (identifier) @function)
(dependency_expression
  name: (identifier) @function)
(function_call
  name: (identifier) @function)
(parameter
  name: (identifier) @variable.parameter)
(module
  name: (identifier) @namespace)
[
  ":="
  "?"
  "=="
  "!="
  "=~"
  "@"
  "="
  "$"
  "*"
  "+"
  "&&"
  "@-"
  "-@"
  "-"
  "/"
  ":"
] @operator
"," @punctuation.delimiter
[
  "{"
  "}"
  "["
  "]"
  "("
  ")"
  "{{"
  "}}"
] @punctuation.bracket
[ "`" "```" ] @punctuation.special
[
  (string)
  (external_command)
] @string
(comment) @_spell @comment
(setting
  left: (identifier) @keyword
  (#any-of? @keyword
    "allow-duplicate-recipes"
    "allow-duplicate-variables"
    "dotenv-filename"
    "dotenv-load"
    "dotenv-path"
    "dotenv-required"
    "export"
    "fallback"
    "ignore-comments"
    "positional-arguments"
    "shell"
    "shell-interpreter"
    "tempdir"
    "windows-powershell"
    "windows-shell"
    "working-directory"))
(attribute
  (identifier) @attribute
  (#any-of? @attribute
    "confirm"
    "doc"
    "extension"
    "group"
    "linux"
    "macos"
    "metadata"
    "no-cd"
    "no-exit-message"
    "no-quiet"
    "openbsd"
    "parallel"
    "positional-arguments"
    "private"
    "script"
    "unix"
    "windows"
    "working-directory"))
