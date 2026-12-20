; From Mitos, under the Mozilla Public License 2.0, without comments.
(line_comment) @comment.line
(block_comment) @comment.block
(identifier) @variable
(import_item
  (identifier) @type
  (#match? @type "^[A-Z]"))
(import_item
  (identifier) @constant
  (#match? @constant "^[A-Z0-9_]+$"))
(import_item
  (identifier) @namespace)
(import_path
  (identifier) @namespace)
(ident_path
  (identifier) @namespace)
((identifier) @type
  (#match? @type "^[A-Z]"))
((identifier) @constant
  (#match? @constant "^[A-Z0-9_]+$"))
(type_specifier
  (identifier) @type)
(function_decl
  (function_header
    (identifier) @function.definition))
(call_expression
  (identifier) @function.call)
(template_list
  [
    (template_args_start)
    (template_args_end)
  ] @punctuation.bracket)
(variable_decl
  (template_list
    (identifier) @keyword.storage.modifier))
(type_specifier
  (template_list
    (identifier) @type))
(template_list
  (template_list
    (identifier) @type))
(attribute
  (identifier) @attribute) @attribute
(attribute
  (identifier) @_attr-name
  (argument_list
    (identifier) @variable.builtin)
  (#eq? @_attr-name "builtin"))
(param
  (identifier) @variable.parameter)
(variable_decl
  (identifier) @variable)
(const_assert_statement) @variable
(struct_decl
  (identifier) @type)
(struct_member
  name: (_) @variable.other.member)
(named_component_expression
  component: (_) @variable.other.member)
(bool_literal) @constant.builtin.boolean
(int_literal) @constant.numeric.integer
(float_literal) @constant.numeric.float
[
  "if"
  "else"
] @keyword.control.conditional
[
  "loop"
  "for"
  "while"
  "break"
  "continue"
] @keyword.control.repeat
"return" @keyword.control.return
[
  "switch"
  "case"
  "default"
  "discard"
] @keyword.control
[
  "import"
  "as"
] @keyword.control.import
"fn" @keyword.function
[
  "var"
  "let"
  "const"
  "struct"
] @keyword.storage.type
[
  "alias"
  "virtual"
  "override"
] @keyword
[
  "-"
  "!"
  "~"
  "*"
  "&"
  "^"
  "|"
  "/"
  "%"
  "+"
  (shift_left)
  (shift_right)
  (less_than)
  (greater_than)
  (less_than_equal)
  (greater_than_equal)
  "=="
  "!="
  "+="
  "-="
  "*="
  "/="
  "%="
  "|="
  "^="
  "++"
  "--"
  "="
  "->"
] @operator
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
  ";"
] @punctuation.delimiter
[
  (preproc_directive)
  "#import"
] @keyword.directive
