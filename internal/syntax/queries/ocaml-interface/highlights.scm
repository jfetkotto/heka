; From Mitos, under the Mozilla Public License 2.0, without comments.
"%" @punctuation.special
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
  "[|"
  "|]"
  "[<"
  "[>"
  "[:"
  ":]"
] @punctuation.bracket
[
  ","
  "."
  ";"
  ":"
  "="
  "|"
  "~"
  "?"
  "+"
  "-"
  "!"
  ">"
  "&"
  "->"
  ";;"
  ":>"
  "+="
  ":="
  ".."
] @punctuation.delimiter
(object_type
  [
    "<"
    ">"
  ] @punctuation.bracket)
(attribute
  [
    "[@"
    "]"
  ] @punctuation.special)
(item_attribute
  [
    "[@@"
    "]"
  ] @punctuation.special)
(floating_attribute
  [
    "[@@@"
    "]"
  ] @punctuation.special)
(extension
  [
    "[%"
    "]"
  ] @punctuation.special)
(item_extension
  [
    "[%%"
    "]"
  ] @punctuation.special)
(quoted_extension
  [
    "{%"
    "}"
  ] @punctuation.special)
(quoted_item_extension
  [
    "{%%"
    "}"
  ] @punctuation.special)
[
  (module_name)
  (module_type_name)
] @namespace
[
  (class_name)
  (class_type_name)
  (type_constructor)
] @type
((type_constructor) @type.builtin
  (#match? @type.builtin
    "^(int|char|bytes|string|float|bool|unit|exn|array|list|option|int32|int64|nativeint|format6|lazy_t|int8x(16|32|64)#?|(int|float)16x(8|16|32)#?|(int|float)32x(4|8|16)#?|(int|float)64x(2|4|8)#?)$"))
[
  (constructor_name)
  (tag)
] @constructor
[
  (value_name)
  (type_variable)
] @variable
(value_pattern) @variable.parameter
(let_binding
  pattern: (value_name) @function
  (parameter))
(let_binding
  pattern: (value_name) @function
  body: [
    (fun_expression)
    (function_expression)
  ])
(value_specification
  (value_name) @function)
(external
  (value_name) @function)
(method_name) @function.method
(infix_expression
  left: (value_path
    (value_name) @function)
  operator: (concat_operator) @operator
  (#eq? @operator "@@"))
(infix_expression
  operator: (rel_operator) @operator
  right: (value_path
    (value_name) @function)
  (#eq? @operator "|>"))
(application_expression
  function: (value_path
    (value_name) @function.call))
((value_name) @function.builtin
  (#match? @function.builtin "^(raise(_notrace)?|failwith|invalid_arg)$"))
[
  (label_name)
  (field_name)
  (instance_variable_name)
] @variable.other.member
(boolean) @constant.builtin.boolean
[
  (number)
  (signed_number)
] @constant.numeric
[
  (string)
  (character)
] @string
(quoted_string
  "{" @string
  "}" @string) @string
(escape_sequence) @constant.character.escape
(conversion_specification) @string.special
[
  "*"
  "#"
  "::"
  "<-"
] @operator
[
  (prefix_operator)
  (sign_operator)
  (pow_operator)
  (mult_operator)
  (add_operator)
  (concat_operator)
  (rel_operator)
  (and_operator)
  (or_operator)
  (assign_operator)
  (hash_operator)
  (indexing_operator)
  (let_operator)
  (let_and_operator)
  (match_operator)
] @operator
(match_expression
  (match_operator) @keyword)
(value_definition
  [
    (let_operator)
    (let_and_operator)
  ] @keyword)
[
  "and"
  "as"
  "assert"
  "begin"
  "class"
  "constraint"
  "do"
  "done"
  "downto"
  "else"
  "end"
  "exception"
  "external"
  "for"
  "fun"
  "function"
  "functor"
  "if"
  "in"
  "include"
  "inherit"
  "initializer"
  "lazy"
  "let"
  "match"
  "method"
  "module"
  "mutable"
  "new"
  "nonrec"
  "object"
  "of"
  "open"
  "private"
  "rec"
  "sig"
  "struct"
  "then"
  "to"
  "try"
  "type"
  "val"
  "virtual"
  "when"
  "while"
  "with"
  "effect"
  "exclave_"
  "stack_"
  "global_"
] @keyword
(attribute_id) @tag
[
  (comment)
  (line_number_directive)
  (directive)
] @comment
