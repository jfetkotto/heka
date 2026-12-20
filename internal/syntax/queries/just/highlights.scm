; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  "export"
  "import"
  "unexport"
] @keyword.control.import
"mod" @keyword.directive
[
  "alias"
  "assert"
  "eager"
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
  alias_name: (identifier) @function)
(assignment
  name: (identifier) @variable)
(shell_variable_name) @variable
(unexport
  name: (identifier) @variable)
(function
  name: (identifier) @function)
(recipe
  name: (identifier) @function)
(recipe_dependency
  name: (identifier) @function)
(function_call
  name: (identifier) @function.builtin.call)
(attribute_named_parameter
  name: (identifier) @variable.parameter)
(function_decl_parameters
  (identifier) @variable.parameter)
(recipe_parameter
  name: (identifier) @variable.parameter)
(mod
  name: (identifier) @namespace)
(module_path
  name: (identifier) @namespace)
(mod
  (path) @string.special.path)
(import
  (path) @string.special.path)
(shebang_line) @keyword.directive
(shebang_line
  (shebang_shell) @string.special)
(shell_expanded_string
  [
    (expansion_short_start)
    (expansion_long_start)
    (expansion_long_middle)
    (expansion_long_end)
  ] @punctuation.special)
[
  "-"
  "-@"
  ":"
  ":="
  "!"
  "!="
  "!~"
  "?"
  "@-"
  "@"
  "*"
  "/"
  "&&"
  "+"
  "++"
  "="
  "=="
  "=~"
  "||"
  "$"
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
[
  "`"
  "```"
] @punctuation.special
(setting
  (boolean) @constant.builtin.boolean)
[
  (string)
  (external_command)
] @string
[
  (escape_sequence)
  (escape_variable_end)
] @constant.character.escape
(comment) @comment.line
(setting
  name: (_) @keyword.function)
(attribute
  name: (identifier) @attribute)
(numeric_error) @error
