; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable
((identifier) @constant
  (#match? @constant "^[A-Z][A-Z\\d_]*$"))
(function_definition
  name: (identifier) @function.definition)
(function_declaration
  name: (identifier) @function.declaration)
(parameter_declaration
  name: (identifier) @variable.parameter)
(field_access
  field: (identifier) @variable.other.member)
(call_expression
  function: (identifier) @function.call)
(call_expression
  function: (field_access
    field: (identifier) @function.method.call))
(builtin_type) @type.builtin
(type
  (identifier) @type)
(any_type) @type
(variable_storage_class) @keyword.storage
(variable_declaration
  name: (identifier) @variable)
(old_variable_declaration
  name: (identifier) @variable)
(preproc_include) @keyword.control.import
(preproc_tryinclude) @keyword.control.import
(system_lib_string) @string
(string_literal) @string
(preproc_assert) @keyword.directive
(preproc_pragma) @keyword.directive
(preproc_arg) @constant
(preproc_macro) @function.macro
(macro_param) @variable.parameter
(preproc_if) @keyword.directive
(preproc_else) @keyword.directive
(preproc_elseif) @keyword.directive
(preproc_endif) @keyword.directive
(preproc_endinput) @keyword.directive
(preproc_define) @keyword.directive
(preproc_define
  name: (identifier) @constant)
(preproc_undefine) @keyword.directive
(preproc_undefine
  name: (identifier) @constant)
(preproc_error) @function.macro
(preproc_warning) @function.macro
(for_statement) @keyword.control.repeat
(condition_statement) @keyword.control.conditional
(while_statement) @keyword.control.repeat
(do_while_statement) @keyword.control.repeat
(switch_statement) @keyword.control.conditional
(switch_case) @keyword.control.conditional
(ternary_expression
  [
    "?"
    ":"
  ] @operator)
(view_as) @function.builtin
(sizeof_expression) @function.macro
(this) @variable.builtin
(hardcoded_symbol) @variable.builtin
(comment) @comment
(parameter_declaration
  defaultValue: (identifier) @constant)
(fixed_dimension) @punctuation.bracket
(dimension) @punctuation.bracket
(escape_sequence) @constant.character.escape
(new_expression
  class: (identifier) @constructor)
(methodmap) @type.definition
(methodmap
  name: (identifier) @type)
(methodmap
  inherits: (identifier) @type)
(methodmap_method_constructor
  name: (identifier) @constructor)
(methodmap_method
  name: (identifier) @function.method)
(methodmap_native
  name: (identifier) @function.method)
(methodmap_property
  name: (identifier) @variable.other.member)
(methodmap_property_getter) @function.method
(methodmap_property_setter) @function.method
(enum_struct) @type.enum.variant
(enum_struct
  name: (identifier) @type)
(enum_struct_field
  name: (identifier) @variable.other.member)
(enum_struct_method
  name: (identifier) @function.method)
(variable_storage_class) @keyword.storage
(visibility) @keyword.storage
(visibility) @keyword.storage
(assertion) @function.builtin
(function_declaration_kind) @keyword.function
[
  "new"
  "delete"
] @keyword.operator
[
  "."
  ","
] @punctuation.delimiter
[
  "+"
  "-"
  "..."
  "*"
  "/"
  "%"
  "++"
  "--"
  "="
  "+="
  "-="
  "*="
  "/="
  "=="
  "!="
  "<"
  ">"
  ">="
  "<="
  "!"
  "&&"
  "||"
  "&"
  "|"
  "~"
  "^"
  "<<"
  ">>"
  ">>>"
  "|="
  "&="
  "^="
  "~="
  "<<="
  ">>="
] @operator
(ignore_argument) @operator
(scope_access) @operator
(rest_operator) @operator
(struct_declaration
  name: (identifier) @variable.builtin)
(typeset) @type.builtin
(typedef) @type.builtin
(functag) @type.builtin
(funcenum) @type.builtin
(typedef_expression) @keyword.function
(enum) @type.enum
(enum
  name: (identifier) @type)
(enum_entry
  name: (identifier) @constant)
(enum_entry
  value: (_) @constant)
(int_literal) @constant.numeric.integer
(char_literal) @constant.character
(float_literal) @constant.numeric.float
(string_literal) @string
(null) @constant.builtin
(bool_literal) @constant.builtin.boolean
((identifier) @constant
  (#match? @constant "INVALID_HANDLE"))
((comment) @diff.plus
  (#match? @diff.plus "^\/[\/\*][\t ]TODO"))
((comment) @diff.plus
  (#match? @diff.plus "^\/[\/\*][\t ]NOTE"))
((comment) @diff.minus
  (#match? @diff.minus "^\/[\/\*][\t ]WARNING"))
[
  "__nullable__"
  "break"
  "case"
  "const"
  "continue"
  "default"
  "delete"
  "do"
  "else"
  "enum"
  "for"
  "forward"
  "funcenum"
  "functag"
  "get"
  "if"
  "methodmap"
  "native"
  "new"
  "property"
  "public"
  "return"
  "set"
  "static"
  "stock"
  "struct"
  "switch"
  "typedef"
  "typeset"
  "void"
  "while"
] @keyword
(packed_string_literal) @string
[
  "if"
  "else"
  "switch"
  "case"
  "default"
] @keyword.control.conditional
[
  "for"
  "while"
  "do"
] @keyword.control.repeat
[
  "return"
  "break"
  "continue"
] @keyword.control.return
