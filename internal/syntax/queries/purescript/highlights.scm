; From Mitos, under the Mozilla Public License 2.0, without comments.
(integer) @constant.numeric.integer
(exp_negation) @constant.numeric.integer
(exp_literal
  (number)) @constant.numeric.float
(char) @constant.character
[
  (string)
  (triple_quote_string)
] @string
(comment) @comment
[
  "("
  ")"
  "{"
  "}"
  "["
  "]"
] @punctuation.bracket
(comma) @punctuation.delimiter
(type) @type
(constructor) @constructor
(module) @namespace
[
  "if"
  "then"
  "else"
  "case"
  "of"
] @keyword.control.conditional
[
  "import"
  "module"
] @keyword.control.import
[
  (operator)
  (type_operator)
  (qualified_module)
  (all_names)
  (wildcard)
  "="
  "|"
  "::"
  "∷"
  "=>"
  "⇒"
  "<="
  "⇐"
  "->"
  "→"
  "<-"
  "←"
  "\\"
  "`"
  "@"
] @operator
(qualified_module
  (module) @constructor)
(qualified_type
  (module) @namespace)
(qualified_variable
  (module) @namespace)
(import
  (module) @namespace)
[
  (where)
  "let"
  "in"
  "class"
  "instance"
  "derive"
  "foreign"
  "data"
  "newtype"
  "type"
  "as"
  "hiding"
  "do"
  "ado"
  "forall"
  "∀"
  "infix"
  "infixl"
  "infixr"
] @keyword
(class_instance
  "else" @keyword)
(type_role_declaration
  "role" @keyword
  role: (type_role) @keyword)
(hole) @label
(variable) @variable
(row_field
  (field_name) @variable.other.member)
(record_field
  (field_name) @variable.other.member)
(record_field
  (field_pun) @variable.other.member)
(record_accessor
  field: [
    (variable)
    (string)
    (triple_quote_string)
  ] @variable.other.member)
(exp_record_access
  field: [
    (variable)
    (string)
    (triple_quote_string)
  ] @variable.other.member)
(signature
  name: (variable) @type)
(function
  name: (variable) @function)
(class_instance
  (instance_name) @function)
(derive_declaration
  (instance_name) @function)
((variable) @constant.builtin.boolean
  (#match? @constant.builtin.boolean "^(true|false)$"))
(exp_ticked
  (_) @operator)
(exp_ticked
  (exp_name
    (variable) @operator))
(exp_ticked
  (exp_name
    (qualified_variable
      (variable) @operator)))
(patterns
  (pat_as
    "@" @namespace))
