; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
[
  ","
  "."
  ":"
] @punctuation.delimiter
[
  "!="
  "%"
  "%="
  "&"
  "&="
  "*"
  "**"
  "**="
  "*="
  "+"
  "+="
  "-"
  "-="
  "/"
  "/="
  "<"
  "<<"
  "<<="
  "<="
  "<="
  "=="
  ">"
  ">="
  ">="
  ">>"
  ">>="
  ">>>"
  ">>>="
  "^"
  "^="
  "|"
  "|="
] @operator
(identifier) @variable
((identifier) @function
  (#is-not? local))
[
  "as"
  "for"
  "impl"
  "let"
  "mut"
  "ref"
  "uni"
  "move"
  "recover"
  (async)
  (await)
] @keyword
"fn" @keyword.function
"import" @keyword.control.import
[
  "and"
  "or"
] @keyword.operator
[
  "type"
  "trait"
] @keyword.storage.type
[
  "extern"
  (modifier)
  (visibility)
] @keyword.storage.modifier
[
  "loop"
  "while"
  (break)
  (next)
] @keyword.control.repeat
"return" @keyword.control.return
[
  "throw"
  "try"
] @keyword.control.exception
[
  "case"
  "else"
  "if"
  "match"
] @keyword.control.conditional
(line_comment) @comment.line
(self) @variable.builtin
(nil) @constant.builtin
[
  (true)
  (false)
] @constant.builtin.boolean
(integer) @constant.numeric.integer
(float) @constant.numeric.float
(string) @string
(escape_sequence) @constant.character.escape
(interpolation
  "${" @punctuation.special
  "}" @punctuation.special)
(constant) @constant
(integer_pattern) @constant.numeric.integer
(string_pattern) @string
(constant_pattern) @constant
(generic_type
  name: _ @type)
(type) @type
(extern_import
  path: _ @string)
(class
  name: _ @type)
(define_field
  name: _ @variable.other.member)
(trait
  name: _ @type)
(implement_trait
  class: _ @type)
(reopen_class
  name: _ @type)
(bound
  name: _ @type)
(method
  name: _ @function)
(external_function
  name: _ @function)
(argument
  name: _ @variable.parameter)
(named_argument
  name: _ @variable.parameter)
(call
  name: _ @function.call)
(field) @variable.other.member
(not
  "!" @operator)
