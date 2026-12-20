; From Mitos, under the Mozilla Public License 2.0, without comments.
(ability) @keyword
(address_literal) @constant
(bool_literal) @constant.builtin.boolean
(num_literal) @constant.numeric
[
  (hex_string_literal)
  (byte_string_literal)
] @string
[
  (line_comment)
  (block_comment)
] @comment
(annotation) @function.macro
(imm_ref
  "&" @keyword.storage.modifier.ref)
(mut_ref
  "&" @keyword.storage.modifier.ref)
(identifier) @variable
(constant_identifier) @constant
((identifier) @constant
  (#match? @constant "^[A-Z][A-Z\\d_]*$"))
(function_identifier) @function
(primitive_type) @type.builtin
(struct_identifier) @type
(pack_expression
  (name_expression
    access: (module_access
      member: (identifier) @type)))
(apply_type
  (module_access
    member: (identifier) @type))
(field_identifier) @variable.other.member
(dot_expression
  access: (name_expression
    (module_access
      member: (identifier) @variable.other.member)))
(call_expression
  (name_expression
    access: (module_access
      member: (identifier) @function.call)))
(macro_call_expression
  access: (macro_module_access
    access: (module_access
      member: (identifier) @function.macro)
    "!" @function.macro))
(module_identifier) @namespace
[
  "*"
  "="
  "!"
] @operator
(binary_operator) @operator
[
  "::"
  "."
  ";"
  ","
] @punctuation.delimiter
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
[
  "abort"
  "as"
  "break"
  "const"
  "continue"
  "copy"
  "else"
  "false"
  "friend"
  "fun"
  "has"
  "if"
  "let"
  "loop"
  "module"
  "move"
  "native"
  "public"
  "return"
  "spec"
  "struct"
  "true"
  "use"
  "while"
  "entry"
  "address"
  "apply"
  "assume"
  "decreases"
  "ensures"
  "except"
  "global"
  "include"
  "internal"
  "local"
  "mut"
  "phantom"
  "post"
  "pragma"
  "schema"
  "succeeds_if"
  "to"
  "where"
  "with"
] @keyword
"mut" @keyword.storage.modifier.mut
