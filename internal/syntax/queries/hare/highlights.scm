; From the grammar hare, under its licence, with the names of scopes changed.
(identifier) @variable
(type) @type
(builtin_type) @type.builtin
(rune) @constant.character
(escape_sequence) @constant.character.escape
(number) @constant.numeric
(float) @constant.numeric.float
(boolean) @constant.builtin.boolean
(ERROR) @_error
(scoped_type_identifier
  (identifier) . (identifier) @type)
(struct_literal
  . (identifier) @type)
((identifier) @constant
  (#lua-match? @constant "^[A-Z_]+$"))
[
  "use"
] @keyword.control.import
(use_statement
  (scoped_type_identifier
    (identifier) @namespace))
(use_statement
  (identifier) @namespace  "{")
(use_statement
  . (identifier) @namespace .)
((scoped_type_identifier
  path: (_) @namespace)
  (#set! "priority" 105))
[
  "def"
  "enum"
  "export"
  "let"
  "struct"
  "type"
  "union"
] @keyword
[
  "fn"
] @keyword.function
[
  "defer"
  "yield"
  "return"
] @keyword.control.return
[
  "as"
  "is"
] @keyword.operator
(type_declaration
  "type" (identifier) @type . "=")
[
  "const"
  "static"
  "nullable"
] @keyword.storage.modifier
[
  "@fini"
  "@init"
  "@test"
  "@noreturn"
  "@packed"
  (declaration_attribute)
] @attribute
((label) @label
  (#set! "priority" 105))
(function_declaration
  "fn" . (identifier) @function)
(call_expression
  . (identifier) @function)
(call_expression
  . (scoped_type_identifier
    . (identifier) . "::" . (identifier) @function.method))
((call_expression
  . (identifier) @function.builtin)
  (#any-of? @function.builtin "align" "assert" "free" "len" "offset" "size"))
(size_expression
  "size" @function.builtin)
((function_declaration
  "fn" . (identifier) @constructor)
  (#eq? @constructor "init"))
((call_expression
  . (identifier) @constructor)
  (#eq? @constructor "init"))
(parameter
  (_) @variable.parameter . ":")
((member_expression
  "." (_) @variable.other.member)
  (#set! "priority" 105))
(field
  . (identifier) @variable.other.member)
(field_assignment
  . (identifier) @variable.other.member)
[
  "for"
] @keyword.control.repeat
[
  "if"
  "else"
  "break"
  "switch"
  "match"
  "case"
] @keyword.control.conditional
[
  "+"
  "-"
  "*"
  "/"
  "%"
  "||"
  "&&"
  "^^"
  "|"
  "&"
  "^"
  "=="
  "!="
  ">"
  ">="
  "<="
  "<"
  "<<"
  ">>"
  "~"
  "!"
  "+="
  "-="
  "*="
  "/="
  "%="
  "<<="
  ">>="
  "|="
  "&="
  "^="
  "||="
  "&&="
  "^^="
  "="
  "?"
] @operator
[ "{" "}" ] @punctuation.bracket
[ "[" "]" ] @punctuation.bracket
[ "(" ")" ] @punctuation.bracket
[
  ".."
  "..."
  "_"
] @punctuation.special
(pointer_type "*" @punctuation.special)
(slice_type "*" @punctuation.special)
(error_type "!" @punctuation.special)
[
  ","
  "."
  ":"
  ";"
  "::"
  "=>"
] @punctuation.delimiter
[
  (string)
  (raw_string)
] @string
[
  (void)
  (null)
] @constant.builtin
(comment) @comment @_spell
