; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable
((identifier) @constant
  (#match? @constant "^[A-Z][A-Z\\d_]*$"))
[
  "sizeof"
  "offsetof"
  "alignof"
  "_Alignof"
  "asm"
  "__asm__"
] @keyword
[
  "enum"
  "struct"
  "typedef"
  "union"
] @keyword.storage.type
[
  (type_qualifier)
  (storage_class_specifier)
] @keyword.storage.modifier
[
  "goto"
  "break"
  "continue"
] @keyword.control
[
  "do"
  "for"
  "while"
] @keyword.control.repeat
[
  "if"
  "else"
  "switch"
  "case"
  "default"
] @keyword.control.conditional
"return" @keyword.control.return
[
  "defined"
  "#define"
  "#elif"
  "#else"
  "#endif"
  "#if"
  "#ifdef"
  "#ifndef"
  "#elifdef"
  "#elifndef"
  "#include"
  (preproc_directive)
] @keyword.directive
"..." @punctuation
[
  ","
  "."
  ":"
  "::"
  ";"
  "->"
] @punctuation.delimiter
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
  "[["
  "]]"
] @punctuation.bracket
[
  "+"
  "-"
  "*"
  "/"
  "++"
  "--"
  "%"
  "=="
  "!="
  ">"
  "<"
  ">="
  "<="
  "&&"
  "||"
  "!"
  "&"
  "|"
  "^"
  "~"
  "<<"
  ">>"
  "="
  "+="
  "-="
  "*="
  "/="
  "%="
  "<<="
  ">>="
  "&="
  "^="
  "|="
  "?"
] @operator
(conditional_expression
  ":" @operator)
(pointer_declarator
  "*" @type.builtin)
(abstract_pointer_declarator
  "*" @type.builtin)
[
  (true)
  (false)
] @constant.builtin.boolean
(enumerator
  name: (identifier) @constant)
(string_literal) @string
(system_lib_string) @string
(null) @constant.builtin
(number_literal) @constant.numeric
(char_literal) @constant.character
(escape_sequence) @constant.character.escape
(field_identifier) @variable.other.member
(statement_identifier) @label
(type_identifier) @type
(primitive_type) @type.builtin
(sized_type_specifier) @type.builtin
(type_definition
  declarator: (type_identifier) @type.definition)
(call_expression
  function: (identifier) @function.call)
(call_expression
  function: (field_expression
    field: (field_identifier) @function.call))
(call_expression
  (argument_list
    (identifier) @variable))
(function_declarator
  declarator: [
    (identifier)
    (field_identifier)
  ] @function.declaration)
((call_expression
  function: (identifier) @function.builtin.call)
  (#match? @function.builtin.call "^__builtin_"))
(parameter_declaration
  declarator: (identifier) @variable.parameter)
(parameter_declaration
  (_
    (identifier) @variable.parameter))
(parameter_declaration
  (_
    (_
      (identifier) @variable.parameter)))
(parameter_declaration
  (_
    (_
      (_
        (identifier) @variable.parameter))))
(parameter_declaration
  (_
    (_
      (_
        (_
          (identifier) @variable.parameter)))))
(parameter_declaration
  (_
    (_
      (_
        (_
          (_
            (identifier) @variable.parameter))))))
(preproc_function_def
  name: (identifier) @function.macro.definition)
(attribute
  name: (identifier) @attribute)
[
  "__attribute__"
  "__declspec"
  "__based"
  "__cdecl"
  "__clrcall"
  "__stdcall"
  "__fastcall"
  "__thiscall"
  "__vectorcall"
] @attribute
((identifier) @constant.builtin
  (#any-of? @constant.builtin
    "stderr" "stdin" "stdout" "__FILE__" "__LINE__" "__DATE__" "__TIME__" "__func__" "__FUNCTION__"
    "__PRETTY_FUNCTION__" "__BASE_FILE__" "__STDC__" "__STDC_VERSION__" "__STDC_HOSTED__"
    "__VA_ARGS__" "__VA_OPT__" "__cplusplus"))
(comment) @comment
(function_definition
  declarator: (function_declarator
    declarator: [
      (identifier)
      (field_identifier)
    ] @function.definition))
(function_definition
  declarator: (_
    declarator: (function_declarator
      declarator: [
        (identifier)
        (field_identifier)
      ] @function.definition)))
(function_definition
  declarator: (_
    declarator: (_
      declarator: (function_declarator
        declarator: [
          (identifier)
          (field_identifier)
        ] @function.definition))))
(function_definition
  declarator: (_
    declarator: (_
      declarator: (_
        declarator: (function_declarator
          declarator: [
            (identifier)
            (field_identifier)
          ] @function.definition)))))
(function_definition
  declarator: (_
    declarator: (_
      declarator: (_
        declarator: (_
          declarator: (function_declarator
            declarator: [
              (identifier)
              (field_identifier)
            ] @function.definition))))))
(function_definition
  declarator: (_
    declarator: (_
      declarator: (_
        declarator: (_
          declarator: (_
            declarator: (function_declarator
              declarator: [
                (identifier)
                (field_identifier)
              ] @function.definition)))))))
(this) @variable.builtin
(null) @constant.builtin
(using_declaration
  ("using"
    "namespace"
    (identifier) @namespace))
(using_declaration
  ("using"
    "namespace"
    (qualified_identifier
      name: (identifier) @namespace)))
((qualified_identifier
  name: (identifier) @type.enum.variant)
  (#match? @type.enum.variant "^[A-Z]"))
(enumerator
  name: (identifier) @type.enum.variant)
(namespace_definition
  name: (namespace_identifier) @namespace)
(namespace_identifier) @namespace
(concept_definition
  name: (identifier) @type)
(alias_declaration
  name: (type_identifier) @type)
(auto) @type.builtin
(ref_qualifier
  [
    "&"
    "&&"
  ] @type.builtin)
(reference_declarator
  [
    "&"
    "&&"
  ] @type.builtin)
(abstract_reference_declarator
  [
    "&"
    "&&"
  ] @type.builtin)
(call_expression
  function: (qualified_identifier
    name: (identifier) @function.call))
(call_expression
  function: (qualified_identifier
    name: (qualified_identifier
      name: (identifier) @function.call)))
(call_expression
  function: (qualified_identifier
    name: (qualified_identifier
      name: (qualified_identifier
        name: (identifier) @function.call))))
(call_expression
  function: (qualified_identifier
    name: (qualified_identifier
      name: (qualified_identifier
        name: (qualified_identifier
          name: (identifier) @function.call)))))
(template_function
  name: (identifier) @function.reference)
(template_method
  name: (field_identifier) @function.method.reference)
(function_declarator
  declarator: (qualified_identifier
    name: (identifier) @function.declaration))
(function_declarator
  declarator: (qualified_identifier
    name: (qualified_identifier
      name: (identifier) @function.declaration)))
(function_declarator
  declarator: (qualified_identifier
    name: (qualified_identifier
      name: (qualified_identifier
        name: (identifier) @function.declaration))))
(function_declarator
  declarator: (qualified_identifier
    name: (qualified_identifier
      name: (qualified_identifier
        name: (qualified_identifier
          name: (identifier) @function.declaration)))))
(function_declarator
  declarator: (field_identifier) @function.method.declaration)
(class_specifier
  (type_identifier) @type
  (field_declaration_list
    (function_definition
      (function_declarator
        (identifier) @constructor.definition)))
  (#eq? @type @constructor.definition))
(destructor_name
  "~" @constructor
  (identifier) @constructor)
(parameter_declaration
  declarator: (reference_declarator
    (identifier) @variable.parameter))
(optional_parameter_declaration
  declarator: (identifier) @variable.parameter)
(template_argument_list
  [
    "<"
    ">"
  ] @punctuation.bracket)
(template_parameter_list
  [
    "<"
    ">"
  ] @punctuation.bracket)
(default_method_clause
  "default" @keyword)
"static_assert" @function.special
[
  "<=>"
  "[]"
  "()"
  "^^"
] @operator
(splice_specifier
  [
    "[:"
    ":]"
  ] @punctuation.bracket)
((identifier) @keyword
  (#eq? @keyword "static_cast"))
((identifier) @keyword
  (#eq? @keyword "dynamic_cast"))
((identifier) @keyword
  (#eq? @keyword "reinterpret_cast"))
((identifier) @keyword
  (#eq? @keyword "const_cast"))
[
  "co_await"
  "co_return"
  "co_yield"
  "concept"
  "delete"
  "new"
  "operator"
  "requires"
  "using"
] @keyword
[
  "catch"
  "noexcept"
  "throw"
  "try"
] @keyword.control.exception
[
  "and"
  "and_eq"
  "bitor"
  "bitand"
  "not"
  "not_eq"
  "or"
  "or_eq"
  "xor"
  "xor_eq"
] @keyword.operator
[
  "class"
  "namespace"
  "typename"
  "template"
] @keyword.storage.type
[
  "constexpr"
  "constinit"
  "consteval"
  "mutable"
] @keyword.storage.modifier
[
  "decltype"
  "explicit"
  "friend"
  "virtual"
  (virtual_specifier)
  "private"
  "protected"
  "public"
  "inline"
] @keyword
(raw_string_literal) @string
(call_expression
  function: (template_function
    name: (identifier) @function.call))
(call_expression
  function: (field_expression
    field: (template_method
      name: (field_identifier) @function.method.call)))
(function_definition
  declarator: (function_declarator
    declarator: (field_identifier) @function.method.definition))
(function_definition
  declarator: (function_declarator
    declarator: (qualified_identifier
      name: (identifier) @function.definition)))
(function_definition
  declarator: (function_declarator
    declarator: (qualified_identifier
      name: (qualified_identifier
        name: (identifier) @function.definition))))
(function_definition
  declarator: (function_declarator
    declarator: (qualified_identifier
      name: (qualified_identifier
        name: (qualified_identifier
          name: (identifier) @function.definition)))))
(function_definition
  declarator: (function_declarator
    declarator: (qualified_identifier
      name: (qualified_identifier
        name: (qualified_identifier
          name: (qualified_identifier
            name: (identifier) @function.definition))))))
