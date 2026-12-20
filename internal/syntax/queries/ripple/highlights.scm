; From Mitos, under the Mozilla Public License 2.0, without comments.
(component_declaration
  "component" @keyword)
(fragment_declaration
  "fragment" @keyword)
(server_block
  "#server" @keyword)
[
  "track"
  "untrack"
] @function.builtin
(identifier) @variable
(member_expression
  property: (identifier) @variable.other.member)
(component_declaration
  name: (identifier) @function)
(fragment_declaration
  name: (identifier) @function)
(function_declaration
  name: (identifier) @function.definition)
(method_definition
  name: (property_name) @function.method.definition)
(call_expression
  function: (identifier) @function.call)
(call_expression
  function: (member_expression
    property: (identifier) @function.method.call))
(required_parameter
  pattern: (identifier) @variable.parameter)
(rest_parameter
  (identifier) @variable.parameter)
(unbox_expression
  "@" @operator.special)
(reactive_array
  "#[" @punctuation.bracket.special)
(reactive_object
  "#{" @punctuation.bracket.special)
(jsx_opening_element
  "<" @tag.delimiter
  name: (jsx_element_name) @tag
  ">" @tag.delimiter)
(jsx_closing_element
  "</" @tag.delimiter
  name: (jsx_element_name) @tag
  ">" @tag.delimiter)
(jsx_self_closing_element
  "<" @tag.delimiter
  name: (jsx_non_namespaced_element_name) @tag
  "/>" @tag.delimiter)
(jsx_opening_element
  name: (jsx_element_name
    (identifier) @tag))
(jsx_closing_element
  name: (jsx_element_name
    (identifier) @tag))
(jsx_self_closing_element
  name: (jsx_non_namespaced_element_name
    (identifier) @tag))
(jsx_opening_element
  name: (jsx_element_name
    (unbox_expression
      (identifier) @tag)))
(jsx_closing_element
  name: (jsx_element_name
    (unbox_expression
      (identifier) @tag)))
(jsx_self_closing_element
  name: (jsx_non_namespaced_element_name
    (unbox_expression
      (identifier) @tag)))
(jsx_attribute
  name: [
    (identifier)
    (jsx_namespace_name)
  ] @attribute)
(jsx_expression
  "{" @punctuation.bracket
  "}" @punctuation.bracket)
(style_element
  "<style" @tag
  ">" @tag.delimiter
  "</style>" @tag)
(style_element
  (raw_text) @string.special)
(type_identifier) @type
(predefined_type) @type.builtin
(type_parameter
  (identifier) @type.parameter)
(string) @string
(template_string) @string
(template_substitution
  "${" @punctuation.special
  "}" @punctuation.special)
(number) @constant.numeric
(true) @constant.builtin.boolean
(false) @constant.builtin.boolean
(null) @constant.builtin
(undefined) @constant.builtin
(regex) @string.regexp
(regex_pattern) @string.regexp
(regex_flags) @string.regexp
(comment) @comment
(unary_expression
  operator: _ @operator)
(binary_expression
  operator: _ @operator)
(ternary_expression
  ":" @operator)
(update_expression
  operator: _ @operator)
[
  "="
  "+="
  "-="
  "*="
  "/="
  "%="
  "^="
  "&="
  "|="
  ">>="
  ">>>="
  "<<="
  "**="
  "&&="
  "||="
  "??="
] @operator
[
  "+"
  "-"
  "*"
  "/"
  "%"
  "**"
  "++"
  "--"
] @operator
[
  "&&"
  "||"
  "??"
  "!"
  "~"
] @operator
[
  "=="
  "==="
  "!="
  "!=="
  "<"
  "<="
  ">"
  ">="
] @operator
[
  "<<"
  ">>"
  ">>>"
  "&"
  "|"
  "^"
] @operator
[
  "if"
  "else"
  "switch"
  "case"
  "default"
  "for"
  "while"
  "do"
  "break"
  "continue"
  "return"
  "throw"
  "try"
  "catch"
  "finally"
] @keyword.control
[
  "await"
  "async"
] @keyword.control
[
  "import"
  "export"
  "from"
  "as"
] @keyword.control.import
[
  "function"
  "class"
  "extends"
  "implements"
  "new"
  "typeof"
  "instanceof"
  "in"
  "of"
  "void"
  "delete"
  "yield"
  "static"
  "get"
  "set"
  "abstract"
  "readonly"
  "declare"
  "override"
] @keyword
[
  "let"
  "const"
  "var"
] @keyword.storage
[
  (this)
  (super)
] @variable.builtin
((identifier) @variable.builtin
  (#any-of? @variable.builtin "arguments" "await" "component" "fragment" "track" "untrack"))
(property_signature
  name: (property_name) @variable.other.member)
(pair
  key: (property_name) @variable.other.member)
(shorthand_property_identifier) @variable.other.member
(shorthand_property_identifier_pattern) @variable.other.member
(private_property_identifier) @variable.other.member
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
[
  "."
  ","
  ";"
  ":"
  "..."
] @punctuation.delimiter
"=>" @operator
(hash_bang_line) @comment
