; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable
(method_declaration
  name: (identifier) @function.method.declaration)
(method_declaration
  name: (identifier) @function.method.definition
  body: (block))
(method_invocation
  name: (identifier) @function.method.call)
(super) @variable.builtin
(annotation
  name: (identifier) @attribute)
(marker_annotation
  name: (identifier) @attribute)
(interface_declaration
  name: (identifier) @type.interface.definition)
(class_declaration
  name: (identifier) @type.class.definition)
(record_declaration
  name: (identifier) @type.struct.definition)
(enum_declaration
  name: (identifier) @type.enum.definition)
((field_access
  object: (identifier) @type)
  (#match? @type "^[A-Z]"))
((scoped_identifier
  scope: (identifier) @type)
  (#match? @type "^[A-Z]"))
(constructor_declaration
  name: (identifier) @constructor.definition)
(compact_constructor_declaration
  name: (identifier) @constructor.definition)
(type_identifier) @type
[
  (boolean_type)
  (integral_type)
  (floating_point_type)
  (floating_point_type)
  (void_type)
] @type.builtin
(type_arguments
  (wildcard
    "?" @type.builtin))
(record_pattern
  .
  (identifier) @type)
(guard
  "when" @keyword.control.conditional)
(field_access
  field: (identifier) @variable.other.member)
((identifier) @constant
  (#match? @constant "^_*[A-Z][A-Z\\d_]+$"))
(underscore_pattern) @comment.unused
((identifier) @comment.unused
  (#eq? @comment.unused "_"))
(this) @variable.builtin
[
  (hex_integer_literal)
  (decimal_integer_literal)
  (octal_integer_literal)
  (binary_integer_literal)
] @constant.numeric.integer
[
  (decimal_floating_point_literal)
  (hex_floating_point_literal)
] @constant.numeric.float
(character_literal) @constant.character
(string_literal) @string
(escape_sequence) @constant.character.escape
(string_interpolation) @none
[
  (true)
  (false)
] @constant.builtin.boolean
(null_literal) @constant.builtin
(line_comment) @comment
(block_comment) @comment
[
  "::"
  "."
  ";"
  ","
] @punctuation.delimiter
[
  "@"
  "..."
] @punctuation.special
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
(type_arguments
  [
    "<"
    ">"
  ] @punctuation.bracket)
(type_parameters
  [
    "<"
    ">"
  ] @punctuation.bracket)
[
  "="
  ">"
  "<"
  "!"
  "~"
  "?"
  ":"
  "->"
  "=="
  ">="
  "<="
  "!="
  "&&"
  "||"
  "++"
  "--"
  "+"
  "-"
  "*"
  "/"
  "&"
  "|"
  "^"
  "%"
  "<<"
  ">>"
  ">>>"
  "+="
  "-="
  "*="
  "/="
  "&="
  "|="
  "^="
  "%="
  "<<="
  ">>="
  ">>>="
] @operator
[
  "abstract"
  "assert"
  "break"
  "case"
  "catch"
  "class"
  "continue"
  "default"
  "do"
  "else"
  "enum"
  "exports"
  "extends"
  "final"
  "finally"
  "if"
  "implements"
  "import"
  "instanceof"
  "interface"
  "module"
  "native"
  "new"
  "non-sealed"
  "open"
  "opens"
  "package"
  "permits"
  "private"
  "protected"
  "provides"
  "public"
  "requires"
  "record"
  "return"
  "sealed"
  "static"
  "strictfp"
  "switch"
  "synchronized"
  "throw"
  "throws"
  "to"
  "transient"
  "transitive"
  "try"
  "uses"
  "volatile"
  "with"
  "yield"
] @keyword
[
  "while"
  "for"
] @keyword.control.repeat
