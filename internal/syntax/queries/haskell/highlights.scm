; From Mitos, under the Mozilla Public License 2.0, without comments.
(variable) @variable
(pattern/wildcard) @variable
(decl/function
  patterns: (patterns
    (_) @variable.parameter))
(expression/lambda
  (_)+ @variable.parameter
  "->")
(decl/function
  (infix
    (pattern) @variable.parameter))
(integer) @constant.numeric.integer
(negation) @constant.numeric.integer
(expression/literal
  (float)) @constant.numeric.float
(char) @constant.character
(string) @string
(unit) @string.special.symbol
(comment) @comment
(haddock) @comment.line.documentation
[
  "("
  ")"
  "{"
  "}"
  "["
  "]"
] @punctuation.bracket
[
  ","
  ";"
] @punctuation.delimiter
[
  "forall"
] @keyword.control.repeat
(pragma) @keyword.directive
[
  "if"
  "then"
  "else"
  "case"
  "cases"
  "of"
] @keyword.control.conditional
[
  "import"
  "qualified"
  "module"
] @keyword.control.import
[
  (operator)
  (constructor_operator)
  (all_names)
  (wildcard)
  "."
  ".."
  "="
  "|"
  "::"
  "=>"
  "->"
  "<-"
  "\\"
  "`"
  "@"
] @operator
(module
  (module_id) @namespace)
[
  "where"
  "let"
  "in"
  "class"
  "instance"
  "pattern"
  "data"
  "newtype"
  "family"
  "type"
  "as"
  "hiding"
  "deriving"
  "via"
  "stock"
  "anyclass"
  "do"
  "mdo"
  "rec"
  "infix"
  "infixl"
  "infixr"
] @keyword
[
  (decl/function
    name: (variable) @function)
  (decl/bind
    name: (variable) @function)
  (decl/signature
    name: (variable) @function)
  (decl/signature
    names: (binding_list
      (variable) @function))
]
(decl/bind
  name: (variable) @variable)
(decl/signature
  name: (variable) @variable
  type: (type))
((decl/signature
  name: (variable) @_name
  type: (type))
  .
  [
    (decl/function
      name: (variable) @variable)
    (decl/bind
      name: (variable) @variable)
  ]
  match: (_)
  (#eq? @_name @variable))
(decl/signature
  name: (variable) @function
  type: (type/apply
    constructor: (name) @_type)
  (#eq? @_type "IO"))
((decl/signature
  name: (variable) @_name
  type: (type/apply
    constructor: (name) @_type)
  (#eq? @_type "IO"))
  .
  [
    (decl/function
      name: (variable) @function)
    (decl/bind
      name: (variable) @function)
  ]
  match: (_)
  (#eq? @_name @function))
((decl/signature) @function
  .
  (decl/function
    name: (variable) @function))
(decl/bind
  name: (variable) @function
  (match
    expression: (expression/lambda)))
(view_pattern
  [
    (expression/variable) @function
    (expression/qualified
      (variable) @function)
  ])
(infix_id
  [
    (variable) @operator
    (qualified
      (variable) @operator)
  ])
(infix
  [
    (variable) @function
    (qualified
      ((module) @namespace
        (variable) @function))
  ]
  .
  (operator))
((expression/variable) @variable
  .
  (operator))
((operator)
  .
  [
    (expression/variable) @variable
    (expression/qualified
      (variable) @variable)
  ])
([
  (expression/variable) @function
  (expression/qualified
    (variable) @function)
]
  .
  (operator) @_op
  (#any-of? @_op "$" "<$>" ">>=" "=<<"))
((infix
  [
    (operator)
    (infix_id
      (variable))
  ]
  .
  [
    (variable) @function
    (qualified
      (variable) @function)
  ])
  .
  (operator) @_op
  (#any-of? @_op "$" "<$>" "=<<"))
([
  (expression/variable) @function
  (expression/qualified
    (variable) @function)
]
  .
  (operator) @_op
  (#any-of? @_op "." ">>>" "***" ">=>" "<=<"))
((infix
  [
    (operator)
    (infix_id
      (variable))
  ]
  .
  [
    (variable) @function
    (qualified
      (variable) @function)
  ])
  .
  (operator) @_op
  (#any-of? @_op "." ">>>" "***" ">=>" "<=<"))
((operator) @_op
  .
  [
    (expression/variable) @function
    (expression/qualified
      (variable) @function)
  ]
  (#any-of? @_op "." ">>>" "***" ">=>" "<=<"))
(decl/function
  name: (variable) @function
  (match
    expression: (infix
      operator: (operator) @_op
      (#any-of? @_op "." ">>>" "***" ">=>" "<=<"))))
(apply
  [
    (expression/variable) @function
    (expression/qualified
      (variable) @function)
  ])
(apply
  .
  (expression/parens
    (infix
      [
        (variable) @function
        (qualified
          (variable) @function)
      ]
      .
      (operator))))
(apply
  .
  (expression/parens
    (infix
      (operator)
      .
      [
        (variable) @function
        (qualified
          (variable) @function)
      ])))
(apply
  (_)
  .
  [
    (expression/variable) @variable
    (expression/qualified
      (variable) @variable)
  ])
(decl/bind
  name: (variable) @function
  (#eq? @function "main"))
(signature
  pattern: (pattern/variable) @function
  type: (quantified_type))
(decl/signature
  name: (variable) @function
  type: (quantified_type))
((decl/signature
  name: (variable) @_name
  type: (quantified_type))
  .
  (decl/bind
    (variable) @function)
  (#eq? @function @_name))
(name) @type
(type/star) @type
(constructor) @constructor
((constructor) @constant.builtin.boolean
  (#any-of? @constant.builtin.boolean "True" "False"))
((variable) @constant.builtin.boolean
  (#eq? @constant.builtin.boolean "otherwise"))
(quoter) @function
(quasiquote
  [
    (quoter) @_name
    (_
      (variable) @_name)
  ]
  (#eq? @_name "qq")
  (quasiquote_body) @string)
(quasiquote
  (_
    (variable) @_name)
  (#eq? @_name "qq")
  (quasiquote_body) @string)
(quasiquote
  (_
    (module) @namespace
    .
    (variable) @function))
((variable) @keyword.control.exception
  (#any-of? @keyword.control.exception
    "error" "undefined" "try" "tryJust" "tryAny" "catch" "catches" "catchJust" "handle" "handleJust"
    "throw" "throwIO" "throwTo" "throwError" "ioError" "mask" "mask_" "uninterruptibleMask"
    "uninterruptibleMask_" "bracket" "bracket_" "bracketOnErrorSource" "finally" "fail"
    "onException" "expectationFailure"))
((variable) @function.builtin
  (#any-of? @function.builtin
    "trace" "traceId" "traceShow" "traceShowId" "traceWith" "traceShowWith" "traceStack" "traceIO"
    "traceM" "traceShowM" "traceEvent" "traceEventWith" "traceEventIO" "flushEventLog" "traceMarker"
    "traceMarkerIO"))
(field_name
  (variable) @variable.other.member)
(import_name
  (name)
  .
  (children
    (variable) @variable.other.member))
