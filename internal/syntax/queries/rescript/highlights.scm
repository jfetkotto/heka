; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 1 patterns, for nodes that the grammar heka uses does not have.
(comment) @comment.line
(comment) @comment.block
[
  "."
  ","
  "|"
] @punctuation.delimiter
[
  "++"
  "+"
  "+."
  "-"
  "-."
  "*"
  "**"
  "*."
  "/."
  "<="
  "=="
  "==="
  "!"
  "!="
  "!=="
  ">="
  "&&"
  "||"
  "="
  ":="
  "->"
  "|>"
  ":>"
  "+="
  (uncurry)
] @operator
(binary_expression
  [
    "<"
    ">"
    "/"
  ] @operator)
[
  "("
  ")"
  "{"
  "}"
  "["
  "]"
] @punctuation.bracket
(polyvar_type
  [
    "["
    "[>"
    "[<"
    "]"
  ] @punctuation.bracket)
[
  "~"
  "?"
  "=>"
  ".."
  "..."
] @punctuation.special
(value_identifier) @variable
((value_identifier) @function.macro
  (#match? @function.macro "^\\.*$"))
[
  (type_identifier)
  (unit_type)
  (list)
  (list_pattern)
] @type
[
  (variant_identifier)
  (polyvar_identifier)
] @constructor
(record_type_field
  (property_identifier) @type)
(object_type
  (field
    (property_identifier) @type))
(record_field
  (property_identifier) @variable.other.member)
(object
  (field
    (property_identifier) @variable.other.member))
(member_expression
  (property_identifier) @variable.other.member)
(module_identifier) @namespace
(list_pattern
  (value_identifier) @variable.parameter)
(spread_pattern
  (value_identifier) @variable.parameter)
[
  (string)
  (template_string)
] @string
(template_substitution
  "${" @punctuation.bracket
  "}" @punctuation.bracket) @embedded
(character) @string.special
(escape_sequence) @string.special
[
  (true)
  (false)
] @constant.builtin.boolean
(number) @constant.numeric
(polyvar) @constant
(polyvar_string) @constant
(parameter
  (value_identifier) @variable.parameter)
(labeled_parameter
  (value_identifier) @variable.parameter)
(function
  parameter: (value_identifier) @variable.parameter)
(parameter
  (tuple_pattern
    (tuple_item_pattern
      (value_identifier) @variable.parameter)))
(parameter
  (array_pattern
    (value_identifier) @variable.parameter))
(parameter
  (record_pattern
    (value_identifier) @variable.parameter))
(decorator_identifier) @keyword.directive
(extension_identifier) @keyword
"%" @keyword
(subscript_expression
  index: (string) @attribute)
(polyvar_type_pattern
  "#" @constant)
[
  "include"
  "open"
] @keyword.control.import
[
  "as"
  "export"
  "external"
  "let"
  "module"
  "mutable"
  "private"
  "rec"
  "type"
  "and"
  "assert"
  "await"
  "with"
  "lazy"
  "constraint"
] @keyword
(function
  "async" @keyword.storage)
(module_unpack
  "unpack" @keyword)
[
  "if"
  "else"
  "switch"
  "when"
] @keyword.control.conditional
[
  "exception"
  "try"
  "catch"
] @keyword.control.exception
(call_expression
  function: (value_identifier) @function.call)
(call_expression
  function: (value_identifier) @keyword.control.exception
  (#eq? @keyword.control.exception "raise"))
[
  "for"
  "in"
  "to"
  "downto"
  "while"
] @keyword.control.conditional
(ternary_expression
  [
    "?"
    ":"
  ] @operator)
(jsx_identifier) @tag
(jsx_element
  open_tag: (jsx_opening_element
    [
      "<"
      ">"
    ] @punctuation.special))
(jsx_element
  close_tag: (jsx_closing_element
    [
      "<"
      "/"
      ">"
    ] @punctuation.special))
(jsx_self_closing_element
  [
    "/"
    ">"
    "<"
  ] @punctuation.special)
(jsx_fragment
  [
    ">"
    "<"
    "/"
  ] @punctuation.special)
(jsx_attribute
  (property_identifier) @attribute)
(regex) @string.regexp
(regex_flags) @keyword.storage.modifier
(dict_entry
  .
  (string) @variable.other.member)
