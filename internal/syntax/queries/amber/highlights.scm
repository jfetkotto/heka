; From Mitos, under the Mozilla Public License 2.0, without comments.
(comment) @comment
[
  "if"
  "loop"
  "for"
  "return"
  "fun"
  "else"
  "then"
  "break"
  "continue"
  "and"
  "or"
  "not"
  "let"
  "pub"
  "main"
  "echo"
  "exit"
  "fun"
  "import"
  "from"
  "as"
  "in"
  "fail"
  "failed"
  "silent"
  "nameof"
  "is"
  "unsafe"
  "trust"
] @keyword
(boolean) @constant.builtin.boolean
(number) @constant.numeric
(null) @constant.builtin
(string) @string
(status) @keyword
(command
  "$" @string)
(handler) @keyword
(block) @punctuation.delimiter
(variable_init) @keyword
(variable_assignment) @punctuation.delimiter
(variable) @variable
(escape_sequence) @constant.character.escape
(type_name_symbol) @type
(interpolation) @punctuation.delimiter
(reference) @keyword
(preprocessor_directive) @comment
(shebang) @comment
(function_definition
  name: (variable) @function.method.definition)
(function_call
  name: (variable) @function.method.call)
(import_statement
  "pub" @keyword
  "import" @keyword
  "from" @keyword)
