; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  "."
  ";"
  ":"
] @punctuation.delimiter
[
  "("
  ")"
  "{"
  "}"
] @punctuation.bracket
(integer) @constant.numeric.integer
(literal) @string
(comment) @comment
(pragma) @attribute
(macro) @function.macro
(module_name) @namespace
(import_directive
  (id) @namespace)
[
  (module)
  (import)
  (open)
] @keyword.control.import
(typed_binding
  (expr) @type)
(record
  (expr) @type)
(data
  (expr) @type)
(signature
  (expr) @type)
(function
  (rhs
    (expr) @type))
(untyped_binding
  (atom) @variable)
(typed_binding
  (atom) @variable)
(field_name) @variable.other.member
(function_name) @function
[
  (data_name)
  (record_name)
] @constructor
((atom) @constant.builtin.boolean
  (#any-of? @constant.builtin.boolean "true" "false" "True" "False"))
"Set" @type.builtin
[
  "where"
  "data"
  "rewrite"
  "postulate"
  "public"
  "private"
  "tactic"
  "Prop"
  "quote"
  "renaming"
  "in"
  "hiding"
  "constructor"
  "abstract"
  "let"
  "field"
  "mutual"
  "infix"
  "infixl"
  "infixr"
  "record"
  "overlap"
  "instance"
  "do"
] @keyword
"=" @operator
