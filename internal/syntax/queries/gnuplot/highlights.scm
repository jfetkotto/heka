; From Mitos, under the Mozilla Public License 2.0, without comments.
"plot" @keyword.control
"splot" @keyword.control
"fit" @keyword.control
"set" @keyword.control
"unset" @keyword.control
"load" @keyword.control
"pause" @keyword.control
(reset_command) @keyword.control
"do" @keyword.control.repeat
"for" @keyword.control.repeat
"array" @type
"using" @keyword.operator
"with" @keyword.operator
"title" @keyword.operator
"notitle" @keyword.operator
"via" @keyword.operator
(identifier) @variable
(function_call
  (expression_list
    (expression
      (identifier) @variable.parameter)))
(function_call
  name: (_) @function.call)
(builtin_function) @function.builtin
(function_definition
  name: (identifier) @function.definition)
(function_definition
  (parameter_list
    (_) @variable.parameter))
(number) @constant.numeric.float
(string) @string
(comment) @comment
(operator) @keyword.operator
(range) @constant
[
  "("
  ")"
  "["
  "]"
] @punctuation.bracket
[
  ","
  ":"
] @punctuation.delimiter
"=" @operator
