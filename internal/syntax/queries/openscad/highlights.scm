; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable
"include" @keyword.control.import
(include_path) @string.special.path
(function_item
  (identifier) @function.definition)
(function_item
  parameters: (parameters
    (parameter
      (assignment
        value: (_) @constant))))
(function_call
  name: (identifier) @function.call)
(function_call
  arguments: (arguments
    (assignment
      name: _ @variable.parameter)))
(module_item
  (identifier) @function.method)
(module_item
  parameters: (parameters
    (parameter
      (assignment
        value: (_) @constant))))
(module_call
  name: (identifier) @function.method)
(module_call
  arguments: (arguments
    (assignment
      name: _ @variable.parameter)))
(assert_expression
  arguments: (arguments
    (assignment
      name: _ @variable.parameter)))
(assert_statement
  arguments: (arguments
    (assignment
      name: _ @variable.parameter)))
(echo_expression
  arguments: (arguments
    (assignment
      name: _ @variable.parameter)))
(echo_expression
  "echo" @function.builtin)
(parameter
  [
    _ @variable.parameter
    (assignment
      name: _ @variable.parameter)
  ])
(special_variable) @variable.builtin
(undef) @constant.builtin
(dot_index_expression
  index: (_) @variable.other.member)
[
  "module"
  "function"
  "let"
  "assign"
  "use"
  "each"
  (assert_statement
    "assert")
  (assert_expression
    "assert")
] @keyword
[
  "||"
  "&&"
  "=="
  "!="
  "<"
  ">"
  "<="
  ">="
  "+"
  "-"
  "*"
  "/"
  "%"
  "^"
  "!"
  ":"
  "="
] @operator
(module_call
  name: (identifier) @function.builtin
  (#any-of? @function.builtin
    "circle" "color" "cube" "cylinder" "difference" "hull" "intersection" "linear_extrude"
    "minkowski" "mirror" "multmatrix" "offset" "polygon" "polyhedron" "projection" "resize" "rotate"
    "rotate_extrude" "scale" "sphere" "square" "surface" "text" "translate" "union" "echo"))
((identifier) @constant.builtin
  (#eq? @constant.builtin "PI"))
[
  "if"
  "else"
] @keyword.control.conditional
(ternary_expression
  [
    "?"
    ":"
  ] @keyword.control.conditional)
[
  "for"
  "intersection_for"
] @keyword.control.repeat
(integer) @constant.numeric.integer
(float) @constant.numeric.float
(string) @string
(escape_sequence) @constant.character.escape
(boolean) @constant.builtin.boolean
(modifier
  [
    "*"
    "!"
    "#"
    "%"
  ] @keyword.storage.modifier)
[
  "{"
  "}"
] @punctuation.bracket
[
  "("
  ")"
] @punctuation.bracket
[
  "["
  "]"
] @punctuation.bracket
[
  ";"
  ","
  "."
] @punctuation.delimiter
[
  (line_comment)
  (block_comment)
] @comment
