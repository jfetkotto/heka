; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  "??"
  "@"
  "="
  "<"
  ">"
  "!"
  "=="
  "!="
  "<="
  ">="
  "&&"
  "||"
  "+"
  "-"
  "**"
  "*"
  "/"
  "~/"
  "%"
  "|>"
] @operator
[
  "?"
  "|"
  "->"
] @operator
[
  ","
  ":"
  "."
  "?."
] @punctuation.delimiter
[
  "("
  ")"
  "]"
  "{"
  "}"
] @punctuation.bracket
[
  "abstract"
  "amends"
  "as"
  "class"
  "extends"
  "external"
  "function"
  "hidden"
  "import"
  "import*"
  "in"
  "let"
  "local"
  "module"
  "new"
  "open"
  "out"
  "typealias"
  "when"
] @keyword
[
  "if"
  "is"
  "else"
] @keyword.control.conditional
"for" @keyword.control.repeat
(importExpr
  "import" @keyword.control.import)
(importExpr
  "import*" @keyword.control.import)
"read" @function.builtin
"read?" @function.builtin
"read*" @function.builtin
"throw" @function.builtin
"trace" @function.builtin
(moduleExpr
  "module" @type.builtin)
(nothingType) @type.builtin
(unknownType) @type.builtin
(outerExpr) @variable.builtin
"super" @variable.builtin
(thisExpr) @variable.builtin
[
  (falseLiteralExpr)
  (nullLiteralExpr)
  (trueLiteralExpr)
] @constant.builtin
(stringConstant) @string
(slStringLiteralExpr) @string
(mlStringLiteralExpr) @string
(escapeSequence) @constant.character.escape
(intLiteralExpr) @constant.numeric.integer
(floatLiteralExpr) @constant.numeric.float
(stringInterpolation
  "\\(" @punctuation.special
  ")" @punctuation.special) @none
(stringInterpolation
  "\\#(" @punctuation.special
  ")" @punctuation.special) @none
(stringInterpolation
  "\\##(" @punctuation.special
  ")" @punctuation.special) @none
(lineComment) @comment
(blockComment) @comment
(docComment) @comment
(identifier) @variable
((identifier) @type
  (#match? @type "^[A-Z]"))
(classProperty
  (identifier) @variable.other.member)
(objectProperty
  (identifier) @variable.other.member)
(qualifiedAccessExpr
  (identifier) @variable.other.member)
(parameterList
  (typedIdentifier
    (identifier) @variable.parameter))
(objectBodyParameters
  (typedIdentifier
    (identifier) @variable.parameter))
(classMethod
  (methodHeader
    (identifier) @function.method))
(objectMethod
  (methodHeader
    (identifier) @function.method))
(unqualifiedAccessExpr
  (identifier) @function
  (argumentList))
(qualifiedAccessExpr
  (identifier) @function.method
  (argumentList))
(clazz
  (identifier) @type)
(typeAlias
  (identifier) @type)
(typeArgumentList
  "<" @punctuation.bracket
  ">" @punctuation.bracket)
(shebangComment) @keyword.directive
