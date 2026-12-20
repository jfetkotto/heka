; From Mitos, under the Mozilla Public License 2.0, without comments.
"%" @punctuation
[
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
  "<<"
  ">>"
] @punctuation.bracket
(boolean) @constant.builtin.boolean
(nil) @constant.builtin
(integer) @constant.numeric.integer
(float) @constant.numeric.float
(char) @constant.character
(identifier) @variable
((identifier) @comment.unused
  (#match? @comment.unused "^_"))
((identifier) @constant.builtin
  (#any-of? @constant.builtin "__MODULE__" "__DIR__" "__ENV__" "__CALLER__" "__STACKTRACE__"))
(comment) @comment
(interpolation
  "#{" @punctuation.special
  "}" @punctuation.special) @embedded
(escape_sequence) @constant.character.escape
[
  (string)
  (charlist)
] @string
[
  (atom)
  (quoted_atom)
  (keyword)
  (quoted_keyword)
] @string.special.symbol
(sigil
  (sigil_name) @__name__
  quoted_start: _ @string.special
  quoted_end: _ @string.special) @string.special
(sigil
  (sigil_name) @__name__
  quoted_start: _ @string
  quoted_end: _ @string
  (#match? @__name__ "^[sS]$")) @string
(sigil
  (sigil_name) @__name__
  quoted_start: _ @string.regexp
  quoted_end: _ @string.regexp
  (#match? @__name__ "^[rR]$")) @string.regexp
(call
  target: (identifier) @function.call)
(call
  target: (dot
    right: (identifier) @function.call))
(call
  target: (dot
    right: (identifier) @variable.other.member) .)
(call
  target: (dot
    left: [
      (alias)
      (atom)
    ]
    right: (identifier) @function.call) .)
(call
  target: (identifier) @keyword
  (#any-of? @keyword
    "def" "defdelegate" "defexception" "defguard" "defguardp" "defimpl" "defmacro" "defmacrop"
    "defmodule" "defn" "defnp" "defoverridable" "defp" "defprotocol" "defstruct"))
(call
  target: (identifier) @keyword
  (#any-of? @keyword
    "alias" "case" "cond" "for" "if" "import" "quote" "raise" "receive" "require" "reraise" "super"
    "throw" "try" "unless" "unquote" "unquote_splicing" "use" "with"))
(call
  target: (identifier) @keyword
  (arguments
    [
      (identifier) @function.call
      (binary_operator
        left: (identifier) @function.call
        operator: "when")
    ])
  (#any-of? @keyword
    "def" "defdelegate" "defguard" "defguardp" "defmacro" "defmacrop" "defn" "defnp" "defp"))
(binary_operator
  operator: "|>"
  right: (identifier) @function)
(call
  target: (identifier) @keyword
  (arguments
    (binary_operator
      operator: "|>"
      right: (identifier) @variable))
  (#any-of? @keyword
    "def" "defdelegate" "defguard" "defguardp" "defmacro" "defmacrop" "defn" "defnp" "defp"))
(binary_operator
  operator: "|>"
  right: (call
    target: (dot
      right: (identifier) @function.call)))
(unary_operator
  operator: "&"
  operand: [
    (integer) @operator
    (binary_operator
      left: [
        (call
          target: (dot
            left: (_)
            right: (identifier) @function.call))
        (identifier) @function.call
      ]
      operator: "/"
      right: (integer) @operator)
  ])
(operator_identifier) @operator
(unary_operator
  operator: _ @operator)
(binary_operator
  operator: _ @operator)
(dot
  operator: _ @operator)
(stab_clause
  operator: _ @operator)
(unary_operator
  operator: "@" @variable.other.member
  operand: [
    (identifier) @variable.other.member
    (call
      target: (identifier) @variable.other.member)
    (boolean) @variable.other.member
    (nil) @variable.other.member
  ])
(unary_operator
  operator: "@" @comment.block.documentation
  operand: (call
    target: (identifier) @_attribute @comment.block.documentation
    (arguments
      [
        (string) @comment.block.documentation
        (charlist) @comment.block.documentation
        (sigil
          quoted_start: _ @comment.block.documentation
          quoted_end: _ @comment.block.documentation) @comment.block.documentation
        (boolean) @comment.block.documentation
      ]))
  (#any-of? @_attribute "moduledoc" "typedoc" "doc"))
(alias) @namespace
(call
  target: (dot
    left: (atom) @namespace))
[
  "when"
  "and"
  "or"
  "not"
  "in"
  "not in"
  "fn"
  "do"
  "end"
  "catch"
  "rescue"
  "after"
  "else"
] @keyword
