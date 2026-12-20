; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  "if"
  "prog"
] @keyword
"let" @keyword
(apply_stmt
  .
  (symbol) @function)
((apply_stmt
  .
  (symbol) @function.builtin)
  (#any-of? @function.builtin "+." "-." "*." "/." "flt" "flt?" "trunc"))
(quasi_list
  .
  (symbol) @function)
"use" @keyword
(use_module_global
  (symbol) @namespace)
(use_module_select
  .
  (symbol) @namespace)
"val" @keyword
(val_definition
  name: (symbol) @constant)
"ext" @keyword
(external_definition
  name: (symbol) @function)
(external_definition
  signature: (signature
    (symbol) @variable.parameter
    (external_type) @type.builtin))
(external_definition
  docstring: (string) @string.documentation)
(external_definition
  return_type: (external_type) @type.builtin)
"def" @keyword
(function_definition
  name: (symbol) @function.definition)
(function_definition
  parameters: (parameters
    (symbol) @variable.parameter))
(function_definition
  docstring: (string) @string.documentation)
"mac" @keyword
(macro_definition
  name: (symbol) @function.definition)
(macro_definition
  parameters: (parameters
    (symbol) @variable.parameter))
(macro_definition
  docstring: (string) @string.documentation)
"\\" @keyword
(lambda_stmt
  parameters: (parameters
    (symbol) @variable.parameter))
(lambda_stmt
  docstring: (string) @string.documentation)
(decons_stmt
  (symbol) @variable.parameter)
(decons_item
  (symbol) @variable.parameter)
(char) @constant.character
(comment) @comment
(number) @constant.numeric
(float) @constant.numeric.float
(string) @string
[
  "("
  ")"
] @punctuation.bracket
(ampersand) @operator
(colon) @operator
(dot) @operator
(tilde) @operator
(tilde_splice) @operator
(backquote) @operator
(quote) @operator
(unquote) @operator
(unquote_splice) @operator
(wildcard) @constant.builtin
"nil" @constant.builtin
"T" @constant.builtin.boolean
"it" @variable.builtin
((symbol) @variable.builtin
  (#eq? @variable.builtin "self"))
(gensym) @variable.special
