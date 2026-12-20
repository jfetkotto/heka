; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 4 patterns, for nodes that the grammar heka uses does not have.
(identifier) @variable
(method_declaration
  name: (identifier) @function.method.declaration)
(method_declaration
  name: (identifier) @function.method.definition
  body: _)
(local_function_statement
  name: (identifier) @function.definition)
(interface_declaration
  name: (identifier) @type)
(class_declaration
  name: (identifier) @type)
(enum_declaration
  name: (identifier) @type)
(struct_declaration
  (identifier) @type)
(record_declaration
  (identifier) @type)
(namespace_declaration
  name: (identifier) @namespace)
(generic_name
  (identifier) @type)
(type_parameter
  (identifier) @type.parameter)
(parameter
  type: (identifier) @type)
(type_argument_list
  (identifier) @type)
(as_expression
  right: (identifier) @type)
(is_expression
  right: (identifier) @type)
(constructor_declaration
  name: (identifier) @constructor)
(destructor_declaration
  name: (identifier) @constructor)
(_
  type: (identifier) @type)
(base_list
  (identifier) @type)
(predefined_type) @type.builtin
(enum_member_declaration
  (identifier) @type.enum.variant)
(real_literal) @constant.numeric.float
(integer_literal) @constant.numeric.integer
(character_literal) @constant.character
[
  (string_literal)
  (raw_string_literal)
  (verbatim_string_literal)
  (interpolated_string_expression)
  (interpolation_start)
  (interpolation_quote)
] @string
(escape_sequence) @constant.character.escape
(boolean_literal) @constant.builtin.boolean
(null_literal) @constant.builtin
(comment) @comment
[
  ";"
  "."
  ","
] @punctuation.delimiter
[
  "--"
  "-"
  "-="
  "&"
  "&="
  "&&"
  "+"
  "++"
  "+="
  "<"
  "<="
  "<<"
  "<<="
  "="
  "=="
  "!"
  "!="
  "=>"
  ">"
  ">="
  ">>"
  ">>="
  ">>>"
  ">>>="
  "|"
  "|="
  "||"
  "?"
  "??"
  "??="
  "^"
  "^="
  "~"
  "*"
  "*="
  "/"
  "/="
  "%"
  "%="
  ":"
  ".."
] @operator
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
  (interpolation_brace)
] @punctuation.bracket
[
  (modifier)
  "this"
  (implicit_type)
] @keyword
[
  "add"
  "alias"
  "as"
  "base"
  "break"
  "catch"
  "checked"
  "class"
  "continue"
  "default"
  "delegate"
  "do"
  "enum"
  "event"
  "explicit"
  "extern"
  "finally"
  "for"
  "foreach"
  "global"
  "goto"
  "implicit"
  "interface"
  "is"
  "lock"
  "namespace"
  "notnull"
  "operator"
  "params"
  "return"
  "remove"
  "sizeof"
  "stackalloc"
  "static"
  "struct"
  "throw"
  "try"
  "typeof"
  "unchecked"
  "using"
  "while"
  "new"
  "await"
  "in"
  "yield"
  "get"
  "set"
  "when"
  "out"
  "ref"
  "from"
  "where"
  "select"
  "record"
  "init"
  "with"
  "let"
  "group"
  "by"
  "into"
  "join"
  "on"
  "equals"
  "orderby"
  "ascending"
  "descending"
] @keyword
[
  "case"
  "else"
  "if"
  "switch"
  "when"
] @keyword.control.conditional
[
  "and"
  "or"
  "not"
] @keyword.operator
[
  "#define"
  "#undef"
  "#if"
  "#elif"
  "#else"
  "#endif"
  "#region"
  "#endregion"
  "#error"
  "#warning"
  "#line"
  "#nullable"
  "#pragma"
] @keyword.directive
[(shebang_directive) "#:"] @keyword.directive
(attribute
  name: (identifier) @attribute)
(attribute_argument
  name: (identifier) @variable.other.member)
(parameter
  name: (identifier) @variable.parameter)
(type_parameter_constraints_clause
  (identifier) @type.parameter)
(member_access_expression
  name: (identifier) @variable.other.member)
(invocation_expression
  (member_access_expression
    name: (identifier) @function.method.call))
(invocation_expression
  function: (identifier) @function.call)
"extension" @keyword.storage.type
(receiver_parameter
  name: (identifier) @variable.parameter)
