; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 2 patterns, for nodes that the grammar heka uses does not have.
(field_identifier) @variable.other.member
(identifier) @variable
(package_identifier) @namespace
(const_spec
  name: (identifier) @constant)
(keyed_element
  .
  (literal_element
    (identifier) @variable.other.member))
(field_declaration
  name: (field_identifier) @variable.other.member)
(parameter_declaration
  (identifier) @variable.parameter)
(variadic_parameter_declaration
  (identifier) @variable.parameter)
(label_name) @label
(call_expression
  function: [
    (identifier) @function.call
    (parenthesized_expression
      (identifier) @function.call)
  ])
(call_expression
  function: [
    (selector_expression
      field: (field_identifier) @function.method.call)
    (parenthesized_expression
      (selector_expression
        field: (field_identifier) @function.method.call))
  ])
(call_expression
  function: [
    (identifier) @function.builtin.call
    (parenthesized_expression
      (identifier) @function.builtin.call)
  ]
  (#match? @function.builtin.call
    "^(append|cap|close|complex|copy|delete|imag|len|make|new|panic|print|println|real|recover|min|max|clear)$"))
(type_identifier) @type
(type_parameter_list
  (type_parameter_declaration
    name: (identifier) @type.parameter))
(method_declaration
  receiver: (parameter_list
    (parameter_declaration
      type: [
        (generic_type
          type_arguments: (type_arguments
            (type_elem
              (type_identifier) @type.parameter)))
        (pointer_type
          (generic_type
            type_arguments: (type_arguments
              (type_elem
                (type_identifier) @type.parameter))))
      ])))
((type_identifier) @type.builtin
  (#match? @type.builtin
    "^(any|bool|byte|comparable|complex128|complex64|error|float32|float64|int|int16|int32|int64|int8|rune|string|uint|uint16|uint32|uint64|uint8|uintptr)$"))
(type_spec
  name: (type_identifier) @type.definition)
(type_alias
  name: (type_identifier) @type.definition)
(function_declaration
  name: (identifier) @function.definition)
((function_declaration
  name: (identifier) @function.public.definition)
  (#match? @function.public.definition "^[A-Z]"))
(method_declaration
  name: (field_identifier) @function.method.definition)
((method_declaration
  name: (field_identifier) @function.method.public.definition)
  (#match? @function.method.public.definition "^[A-Z]"))
(method_elem
  name: (field_identifier) @function.method.declaration)
((method_elem
  name: (field_identifier) @function.method.public.declaration)
  (#match? @function.method.public.declaration "^[A-Z]"))
(blank_identifier) @comment.unused
((identifier) @comment.unused
  (#eq? @comment.unused "_"))
[
  "--"
  "-"
  "-="
  ":="
  "!"
  "!="
  "..."
  "*"
  "*="
  "/"
  "/="
  "&"
  "&&"
  "&="
  "%"
  "%="
  "^"
  "^="
  "+"
  "++"
  "+="
  "<-"
  "<"
  "<<"
  "<<="
  "<="
  "="
  "=="
  ">"
  ">="
  ">>"
  ">>="
  "|"
  "|="
  "||"
  "&^"
  "&^="
  "~"
] @operator
[
  "default"
  "type"
] @keyword
[
  "defer"
  "go"
  "goto"
] @keyword.control
[
  "if"
  "else"
  "switch"
  "select"
  "case"
] @keyword.control.conditional
[
  "for"
  "range"
] @keyword.control.repeat
[
  "import"
  "package"
] @keyword.control.import
[
  "return"
  "continue"
  "break"
  "fallthrough"
] @keyword.control.return
"func" @keyword.function
[
  "var"
  "chan"
  "interface"
  "map"
  "struct"
] @keyword.storage.type
"const" @keyword.storage.modifier
[
  ":"
  "."
  ","
  ";"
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
  (interpreted_string_literal)
  (raw_string_literal)
] @string
(rune_literal) @constant.character
(escape_sequence) @constant.character.escape
(int_literal) @constant.numeric.integer
[
  (float_literal)
  (imaginary_literal)
] @constant.numeric.float
[
  (true)
  (false)
] @constant.builtin.boolean
[
  (nil)
  (iota)
] @constant.builtin
(comment) @comment
(source_file
  (comment) @comment.block.documentation
  .
  (comment)*
  .
  [
    (package_clause)
    (type_declaration)
    (function_declaration)
    (method_declaration)
    (var_declaration)
    (const_declaration)
    (var_spec)
    (const_spec)
  ])
(function_declaration
  name: (identifier) @function.declaration
  !body)
(method_declaration
  name: (field_identifier) @function.method.declaration
  !body)
(type_spec
  name: (type_identifier) @type.struct.definition
  type: (struct_type))
(type_spec
  name: (type_identifier) @type.interface.definition
  type: (interface_type))
(type_alias
  name: (type_identifier) @type.alias.definition)
((function_declaration
  name: (identifier) @function.public.declaration
  !body)
  (#match? @function.public.declaration "^[A-Z]"))
((method_declaration
  name: (field_identifier) @function.method.public.declaration
  !body)
  (#match? @function.method.public.declaration "^[A-Z]"))
(css_declaration
  name: (css_identifier) @function)
(script_declaration
  name: (script_identifier) @function)
(component_declaration
  name: (component_identifier) @function)
(tag_start
  name: (_) @tag)
(tag_end
  name: (_) @tag)
(self_closing_tag
  name: (_) @tag)
(tag_start
  [
    "<"
    ">"
  ] @punctuation.bracket)
(tag_end
  [
    "</"
    ">"
  ] @punctuation.bracket)
(self_closing_tag
  [
    "<"
    "/>"
  ] @punctuation.bracket)
(style_tag_start
  "style" @tag)
(style_tag_end
  "style" @tag)
(self_closing_style_tag
  "style" @tag)
(style_tag_start
  [
    "<"
    ">"
  ] @punctuation.bracket)
(style_tag_end
  [
    "</"
    ">"
  ] @punctuation.bracket)
(self_closing_style_tag
  [
    "<"
    "/>"
  ] @punctuation.bracket)
(script_tag_start
  "script" @tag)
(script_tag_end
  "script" @tag)
(self_closing_script_tag
  "script" @tag)
(script_tag_start
  [
    "<"
    ">"
  ] @punctuation.bracket)
(script_tag_end
  [
    "</"
    ">"
  ] @punctuation.bracket)
(self_closing_script_tag
  [
    "<"
    "/>"
  ] @punctuation.bracket)
(attribute
  name: (attribute_name) @attribute)
(attribute
  value: (quoted_attribute_value) @string)
(css_property
  name: (css_property_name) @variable.other.member)
(css_property
  value: (css_property_value) @constant)
(dynamic_class_attribute_value) @function.method
((attribute
  name: (attribute_name) @attribute
  value: (quoted_attribute_value
    (attribute_value) @markup.link.url))
  (#any-of? @attribute "href" "src"))
((element
  (tag_start
    name: (_) @tag)
  (element_text) @markup.link.label)
  (#eq? @tag "a"))
((element
  (tag_start
    name: (_) @tag)
  (element_text) @markup.bold)
  (#any-of? @tag "strong" "b"))
((element
  (tag_start
    name: (_) @tag)
  (element_text) @markup.italic)
  (#any-of? @tag "em" "i"))
((element
  (tag_start
    name: (_) @tag)
  (element_text) @markup.strikethrough)
  (#any-of? @tag "s" "del"))
(component_import
  name: (component_identifier) @function)
(component_render) @function
"@" @operator
[
  "templ"
  "css"
  "type"
] @keyword.storage.type
(script_declaration
  "script" @keyword.storage.type)
[
  "{{"
  "}}"
] @punctuation.bracket
(element_comment) @comment
