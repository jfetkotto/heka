; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  (line_comment)
  (block_comment)
] @comment
(bool) @constant.builtin.boolean
(integer) @constant.numeric.integer
(float) @constant.numeric.float
(character) @constant.character
(string) @string
(source_file
  docstring: (string) @string.special)
(entity
  docstring: (string) @string.special)
(method
  docstring: (string) @string.special)
(behavior
  docstring: (string) @string.special)
(constructor
  docstring: (string) @string.special)
(method
  body: (block
    .
    (string) @string.special))
(behavior
  body: (block
    .
    (string) @string.special))
(constructor
  body: (block
    .
    (string) @string.special))
(field
  docstring: (string) @string.special)
[
  "("
  ")"
  "{"
  "}"
  "["
  "]"
] @punctuation.bracket
[
  ";"
  "."
  ","
] @punctuation.delimiter
(this) @variable.builtin
(field
  name: (identifier) @variable.other.member)
"use" @keyword.control.import
[
  "for"
  "in"
  "while"
  "do"
  "repeat"
  "until"
] @keyword.control.repeat
[
  "if"
  "ifdef"
  "iftype"
  "then"
  "elseif"
  "else"
  "match"
] @keyword.control.conditional
[
  "break"
  "continue"
  "return"
  "error"
  "compile_error"
  "compile_intrinsic"
] @keyword.control.return
[
  "recover"
  "consume"
  "end"
  "try"
  "with"
] @keyword.control
[
  "as"
  "is"
  "isnt"
  "not"
  "and"
  "or"
  "xor"
  "digestof"
  "addressof"
  (location)
] @keyword.operator
(entity_type) @keyword.storage.type
[
  "var"
  "let"
  "embed"
] @keyword.storage
[
  "fun"
  "be"
  "new"
] @keyword.function
[
  (cap)
  (gencap)
  "where"
] @keyword
[
  (partial)
  "=>"
  "~"
  ".>"
  "+"
  "-"
  "*"
  "/"
  "%"
  "%%"
  "+~"
  "-~"
  "/~"
  "*~"
  "%~"
  "%%~"
  ">>"
  "<<"
  ">>~"
  "<<~"
  "=="
  "!="
  ">"
  "<"
  ">="
  "<="
] @operator
(identifier) @variable
((identifier) @constructor
  (#match? @constructor "^[A-Z]"))
(entity
  name: (identifier) @type)
(nominal_type
  name: (identifier) @type)
(typeparams
  (typeparam
    name: (identifier) @type))
(constructor
  name: (identifier) @constructor)
(method
  name: (identifier) @function.method)
(behavior
  name: (identifier) @function.method)
(field_access
  base: (this)
  field: (identifier) @variable.other.member)
(call
  callee: (field_access
    field: (identifier) @function.method.call))
(call
  callee: (identifier) @function.call)
(ffi_call
  name: (_) @function)
(partial_application
  function: (identifier) @function.method)
(chain
  function: (identifier) @function.method)
(field
  name: (identifier) @variable.other.member)
(param
  (identifier) @variable.parameter)
(lambdaparam
  (identifier) @variable.parameter)
(annotations
  (identifier) @attribute)
