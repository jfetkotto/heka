; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  (block_comment)
  (line_comment)
] @comment
[
  "abstype"
  "and"
  "andalso"
  "as"
  "case"
  "datatype"
  "do"
  "else"
  "end"
  "exception"
  "fn"
  "fun"
  "handle"
  "if"
  "in"
  "infix"
  "infixr"
  "let"
  "local"
  "nonfix"
  "of"
  "op"
  "open"
  "orelse"
  "raise"
  "rec"
  "then"
  "type"
  "val"
  "with"
  "withtype"
  "while"
  "eqtype"
  "functor"
  "include"
  "sharing"
  "sig"
  "signature"
  "struct"
  "structure"
  "where"
] @keyword
(integer_scon) @constant.numeric.integer
(real_scon) @constant.numeric.float
(word_scon) @constant.numeric
(string_scon) @string
(char_scon) @constant.character
(fn_ty
  "->" @type)
(tuple_ty
  "*" @type)
(paren_ty
  [
    "("
    ")"
  ] @type)
(tyvar_ty
  (tyvar) @type)
(record_ty
  [
    "{"
    ","
    "}"
  ] @type
  (tyrow
    [
      (lab)
      ":"
    ] @type)?
  (ellipsis_tyrow
    [
      "..."
      ":"
    ] @type)?)
(tycon_ty
  (tyseq
    [
      "("
      ","
      ")"
    ] @type)?
  (longtycon) @type)
((vid) @constructor
  (#match? @constructor "^[A-Z].*"))
((vid) @constant.builtin
  (#eq? @constant.builtin "nil"))
((vid) @constant.builtin.boolean
  (#match? @constant.builtin.boolean "^(true|false)$"))
((vid) @operator
  (#eq? @operator "::"))
((vid) @keyword.storage.modifier
  (#eq? @keyword.storage.modifier "ref"))
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
[
  "."
  ","
  ":"
  ";"
  "|"
  "=>"
  ":>"
] @punctuation.delimiter
