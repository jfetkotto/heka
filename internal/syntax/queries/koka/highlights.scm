; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  (linecomment)
  (blockcomment)
] @comment
(string) @string
(char) @constant.character
(escape) @constant.character.escape
(float) @constant.numeric.float
(int) @constant.numeric.integer
(matchrule
  "|" @punctuation.delimiter)
(tatomic
  "|" @punctuation.delimiter)
[
  ","
  "->"
  "."
  ":"
  "::"
  "<-"
  ";"
] @punctuation.delimiter
[
  "<"
  ">"
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
[
  "as"
  (externtarget)
  "forall"
  "handle"
  "handler"
  "in"
  "infix"
  "infixl"
  "infixr"
  "mask"
  (behindmod)
  (pub)
  "some"
] @keyword
(constructor
  "lazy" @keyword)
(matchexpr
  "lazy" @keyword)
[
  (con)
  "ctl"
  "fn"
  "fun"
] @keyword.function
"with" @keyword.control
[
  "elif"
  "else"
  "if"
  "match"
  "then"
] @keyword.control.conditional
[
  "import"
  "module"
] @keyword.control.import
[
  "alias"
  "effect"
  "struct"
  "type"
  "val"
  "var"
] @keyword.storage.type
[
  "abstract"
  "extern"
  "final"
  (inlinemod)
  (externinline)
  (typemod)
  (structmod)
  (effectmod)
  "named"
  (override)
  (controlmod)
  (tailmod)
] @keyword.storage.modifier
(fipmod
  [
    "fip"
    "fbip"
  ] @keyword.storage.modifier)
"return" @keyword.control.return
[
  "!"
  "~"
  "="
  ":="
  (idop)
  (op)
  (qidop)
] @operator
(modulepath) @namespace
(pattern
  (identifier
    (varid) @variable))
(paramid
  (identifier
    (varid) @variable.parameter))
(pparameter
  (pattern
    (identifier
      (varid) @variable.parameter)))
(pparameter
  (qimplicit) @variable.parameter)
(puredecl
  (binder
    (qidentifier) @constant))
(argument
  [
    (identifier)
    (qimplicit)
  ] @variable.parameter
  "="
  (expr))
(typecon
  [
    (varid)
    (qvarid)
  ] @type)
(tbinder
  (varid) @type)
(typeid
  (varid) @type)
(typedecl
  "effect"
  (varid) @type)
(fundecl
  (identifier) @function)
(puredecl
  (qidentifier) @function)
(externdecl
  (qidentifier) @function)
(opclause
  (qidentifier) @function)
(operation
  (identifier) @function)
(opexpr
  (atom
    (name) @function)
  .
  [
    call: "("
    (arguments)?
    ")"
    trailing_lambda: [
      (block)
      (fnexpr)
    ]
  ])
(opexpr
  (atom)
  (name) @function)
(ntlexpr
  (atom
    (name) @function)
  .
  ("("
    (arguments)?
    ")"))
(ntlexpr
  (atom)
  (name) @function)
[
  (conid)
  (qconid)
] @constructor
[
  "initially"
  "finally"
] @function.builtin
