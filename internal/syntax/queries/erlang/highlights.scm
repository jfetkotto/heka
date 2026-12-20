; From Mitos, under the Mozilla Public License 2.0, without comments.
(tripledot) @comment.unused
[
  (comment)
  (line_comment)
  (shebang)
] @comment
(variable) @variable
(atom) @string.special.symbol
((atom) @constant.builtin.boolean
  (#any-of? @constant.builtin.boolean "true" "false"))
[
  (string)
  (sigil)
] @string
(character) @constant.character
(escape_sequence) @constant.character.escape
(integer) @constant.numeric.integer
(float) @constant.numeric.float
[
  ","
  "."
  "-"
  ";"
] @punctuation.delimiter
[
  "("
  ")"
  "#"
  "{"
  "}"
  "["
  "]"
  "<<"
  ">>"
] @punctuation.bracket
(binary_operator
  operator: _ @operator)
(unary_operator
  operator: _ @operator)
[
  "/"
  ":"
  "->"
] @operator
(binary_operator
  left: (atom) @function
  operator: "/"
  right: (integer) @constant.numeric.integer)
((binary_operator
  operator: _ @keyword.operator)
  (#match? @keyword.operator "^\\w+$"))
((unary_operator
  operator: _ @keyword.operator)
  (#match? @keyword.operator "^\\w+$"))
(function_clause
  name: (atom) @function)
(call
  module: (atom) @namespace)
(call
  function: (atom) @function.call)
(stab_clause
  name: (atom) @function)
(function_capture
  module: (atom) @namespace)
(function_capture
  function: (atom) @function)
(attribute
  name: (atom) @keyword)
[
  "case"
  "fun"
  "if"
  "of"
  "when"
  "end"
  "receive"
  "try"
  "catch"
  "after"
  "begin"
  "maybe"
] @keyword
(attribute
  name: (atom) @keyword
  (arguments
    (atom) @namespace)
  (#any-of? @keyword "module" "behaviour" "behavior"))
(attribute
  name: (atom) @keyword
  (arguments
    .
    (atom) @namespace)
  (#eq? @keyword "import"))
(attribute
  name: (atom) @keyword
  (arguments
    .
    [
      (atom) @type
      (macro)
    ]
    [
      (tuple
        (atom)? @variable.other.member)
      (tuple
        (binary_operator
          left: (atom) @variable.other.member
          operator: [
            "="
            "::"
          ]))
      (tuple
        (binary_operator
          left: (binary_operator
            left: (atom) @variable.other.member
            operator: "=")
          operator: "::"))
    ])
  (#eq? @keyword "record"))
(attribute
  name: (atom) @keyword
  (arguments
    .
    [
      (atom) @constant
      (variable) @constant
      (call
        function: [
          (variable)
          (atom)
        ] @keyword.directive)
    ])
  (#eq? @keyword "define"))
(attribute
  name: (atom) @keyword
  (arguments
    (_) @keyword.directive)
  (#any-of? @keyword "ifndef" "ifdef"))
(attribute
  name: (atom) @keyword
  module: (atom) @namespace
  (#any-of? @keyword "spec" "callback"))
(attribute
  name: (atom) @keyword
  (arguments
    [
      (string)
      (sigil)
    ] @comment.block.documentation)
  (#any-of? @keyword "doc" "moduledoc"))
((attribute
  name: (atom) @keyword
  (stab_clause
    pattern: (arguments
      (variable)? @variable.parameter)
    body: (variable)? @variable.parameter))
  (#any-of? @keyword "spec" "callback"))
(function_clause
  pattern: (arguments
    (variable) @variable.parameter))
(stab_clause
  pattern: (arguments
    (variable) @variable.parameter))
((attribute
  name: (atom) @keyword
  (arguments
    (binary_operator
      left: (call
        (arguments
          (variable) @variable.parameter))
      operator: "::")))
  (#any-of? @keyword "type" "opaque" "nominal"))
((attribute
  name: (atom) @keyword
  (arguments
    (call
      (arguments
        (variable) @variable.parameter))))
  (#eq? @keyword "define"))
(record_content
  (binary_operator
    left: (atom) @variable.other.member
    operator: "="))
(record
  field: (atom) @variable.other.member)
(record
  name: (atom) @type)
((variable) @comment.unused
  (#match? @comment.unused "^_"))
(macro
  "?"+ @keyword.directive
  name: (_) @keyword.directive)
(macro
  "?"+ @constant
  name: (_) @constant
  !arguments)
