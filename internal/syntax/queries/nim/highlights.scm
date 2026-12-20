; From Mitos, under the Mozilla Public License 2.0, without comments.
((identifier) @constant
  (#match? @constant "^[A-Z][A-Z0-9_]*$"))
((identifier) @type
  (#match? @type "^[A-Z][a-z]"))
(comment) @comment.line
(block_comment) @comment.block
[
  (documentation_comment)
  (block_documentation_comment)
] @comment.block.documentation
(nil_literal) @constant.builtin
(char_literal) @constant.character
(escape_sequence) @constant.character.escape
(custom_numeric_literal) @constant.numeric
(integer_literal) @constant.numeric.integer
(float_literal) @constant.numeric.float
[
  (long_string_literal)
  (raw_string_literal)
  (generalized_string)
  (interpreted_string_literal)
] @string
[
  "."
  ","
  ";"
  ":"
] @punctuation.delimiter
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
  "{."
  ".}"
] @punctuation.bracket
[
  "and"
  "or"
  "xor"
  "not"
  "div"
  "mod"
  "shl"
  "shr"
  "from"
  "as"
  "of"
  "in"
  "notin"
  "is"
  "isnot"
] @keyword.operator
[
  (operator)
  "="
] @operator
(infix_expression
  operator: _ @operator)
(prefix_expression
  operator: _ @operator)
(pragma_list
  (identifier)? @attribute
  (colon_expression
    (identifier) @attribute)?)
[
  "import"
  "export"
  "include"
  "from"
] @keyword.control.import
(import_statement
  [
    (identifier) @namespace
    (expression_list
      (identifier) @namespace)
    (except_clause
      "except" @keyword.control.import
      (expression_list
        (identifier) @namespace))
  ])
(import_from_statement
  (identifier) @namespace
  (expression_list
    (identifier) @namespace))
(include_statement
  (expression_list
    (identifier) @namespace))
(export_statement
  (expression_list
    (identifier) @namespace))
[
  "if"
  "when"
  "case"
  "elif"
  "else"
] @keyword.control.conditional
(of_branch
  "of" @keyword.control.conditional)
"block" @keyword.control
(block
  label: (_) @label)
[
  "for"
  "while"
  "continue"
  "break"
] @keyword.control.repeat
(for
  "in" @keyword.control.repeat)
[
  "return"
  "yield"
] @keyword.control.return
[
  "try"
  "except"
  "finally"
  "raise"
] @keyword.control.exception
[
  "asm"
  "bind"
  "mixin"
  "defer"
  "static"
] @keyword
[
  "let"
  "var"
  "const"
  "type"
  "object"
  "tuple"
  "enum"
  "concept"
] @keyword.storage.type
(var_type
  "var" @keyword.storage.modifier)
(out_type
  "out" @keyword.storage.modifier)
(distinct_type
  "distinct" @keyword.storage.modifier)
(ref_type
  "ref" @keyword.storage.modifier)
(pointer_type
  "ptr" @keyword.storage.modifier)
(var_parameter
  "var" @keyword.storage.modifier)
(type_parameter
  "type" @keyword.storage.modifier)
(static_parameter
  "static" @keyword.storage.modifier)
(ref_parameter
  "ref" @keyword.storage.modifier)
(pointer_parameter
  "ptr" @keyword.storage.modifier)
(type_section
  (type_declaration
    (type_symbol_declaration
      name: (_) @type)))
(enum_field_declaration
  (symbol_declaration
    name: (_) @type.enum.variant))
(variant_declaration
  alternative: (of_branch
    values: (expression_list
      (_) @type.enum.variant)))
(case
  (of_branch
    values: (expression_list
      (_) @constant)))
(type_expression
  [
    (identifier) @type
    (bracket_expression
      [
        (identifier) @type
        (argument_list
          (identifier) @type)
      ])
    (tuple_construction
      [
        (identifier) @type
        (bracket_expression
          [
            (identifier) @type
            (argument_list
              (identifier) @type)
          ])
      ])
  ])
(call
  function: (bracket_expression
    right: (argument_list
      (identifier) @type)))
(infix_expression
  operator: [
    "is"
    "isnot"
  ]
  right: (_) @type)
(except_branch
  values: (expression_list
    [
      (identifier) @type
      (infix_expression
        left: (identifier) @type
        operator: "as"
        right: (_) @variable)
    ]))
[
  "proc"
  "func"
  "method"
  "converter"
  "iterator"
  "template"
  "macro"
] @keyword.function
(exported_symbol
  "*" @attribute)
(_
  "=" @punctuation.delimiter
  [
    body: (_)
    value: (_)
  ])
(proc_declaration
  name: (_) @function)
(func_declaration
  name: (_) @function)
(iterator_declaration
  name: (_) @function)
(converter_declaration
  name: (_) @function)
(method_declaration
  name: (_) @function.method.definition)
(template_declaration
  name: (_) @function.macro)
(macro_declaration
  name: (_) @function.macro.definition)
(symbol_declaration
  name: (_) @variable)
(dot_expression
  right: (identifier) @variable.other.member)
(call
  function: [
    (identifier) @function.call
    (dot_expression
      right: (identifier) @function.call)
    (bracket_expression
      left: [
        (identifier) @function.call
        (dot_expression
          right: (identifier) @function.call)
      ])
  ])
(generalized_string
  function: [
    (identifier) @function
    (dot_expression
      right: (identifier) @function)
    (bracket_expression
      left: [
        (identifier) @function
        (dot_expression
          right: (identifier) @function)
      ])
  ])
(dot_generic_call
  function: (_) @function)
(parameter_declaration
  (symbol_declaration_list
    (symbol_declaration
      name: (_) @variable.parameter)))
(argument_list
  (equal_expression
    left: (_) @variable.parameter))
(concept_declaration
  parameters: (parameter_list
    (identifier) @variable.parameter))
(field_declaration
  (symbol_declaration_list
    (symbol_declaration
      name: (_) @variable.other.member)))
(call
  (argument_list
    (colon_expression
      left: (_) @variable.other.member)))
(tuple_construction
  (colon_expression
    left: (_) @variable.other.member))
(variant_declaration
  (variant_discriminator_declaration
    (symbol_declaration_list
      (symbol_declaration
        name: (_) @variable.other.member))))
[
  "cast"
  "discard"
  "do"
] @keyword
(blank_identifier) @variable.builtin
(dot_expression
  left: (identifier) @variable)
((identifier) @variable.builtin
  (#eq? @variable.builtin "result"))
((identifier) @constant.builtin
  (#match? @constant.builtin
    "^(NaN|Inf|NegInf|isMainModule|appType|CompileDate|CompileTime|cpuEndian|hostOS|hostCPU|NimVersion|NimMajor|NimMinor|NimPatch|nimvm|QuitSuccess|QuitFailure)$"))
((identifier) @constant.builtin.boolean
  (#any-of? @constant.builtin.boolean "true" "false" "on" "off"))
((identifier) @type.builtin
  (#match? @type.builtin
    "^(int|int8|int16|int32|int64|uint|uint8|uint16|uint32|uint64|float|float32|float64|bool|char|string|cstring|pointer|ptr|ref|void|auto|any|type|typed|untyped|typedesc|range|array|openArray|openarray|varargs|seq|set|tuple|object|enum|concept|distinct|proc|iterator|cstringArray|csize|csize_t|clonglong|culonglong|clong|culong|cint|cuint|cshort|cushort|cchar|cschar|cuchar|cfloat|cdouble|clongdouble|byte|Natural|Positive|sink|lent|owned|iterable|static)$"))
(method_declaration
  name: (_) @function.method.declaration
  !body)
