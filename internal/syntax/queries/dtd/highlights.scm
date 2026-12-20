; From the grammar dtd, under its licence, with the names of scopes changed.
(EncName) @string.special
(VersionNum) @constant.numeric
(PI) @embedded
(EntityRef) @constant
(CharRef) @constant
(PEReference) @constant
(PubidLiteral) @string.special
(Comment) @comment
(ERROR) @_error
"xml" @keyword
[ "version" "encoding" ] @variable.other.member
(PI (PITarget) @keyword)
(elementdecl
  "ELEMENT" @keyword
  (Name) @tag)
(contentspec
  (_ (Name) @variable.other.member))
"#PCDATA" @type.builtin
[ "EMPTY" "ANY" ] @string.special.symbol
[ "*" "?" "+" ] @operator
(GEDecl
  "ENTITY" @keyword
  (Name) @constant)
(GEDecl (EntityValue) @string)
(NDataDecl
  "NDATA" @keyword
  (Name) @label)
(PEDecl
  "ENTITY" @keyword
  "%" @operator
  (Name) @constant)
(PEDecl (EntityValue) @string)
(NotationDecl
  "NOTATION" @keyword
  (Name) @constant)
(NotationDecl
  (ExternalID
    (SystemLiteral (URI) @string.special)))
(AttlistDecl
  "ATTLIST" @keyword
  (Name) @tag)
(AttDef (Name) @variable.other.member)
(AttDef (Enumeration (Nmtoken) @string))
(DefaultDecl (AttValue) @string)
[
  (StringType)
  (TokenizedType)
] @type.builtin
(NotationType "NOTATION" @type.builtin)
[
  "#REQUIRED"
  "#IMPLIED"
  "#FIXED"
] @attribute
((EntityRef) @constant.builtin
 (#any-of? @constant.builtin
   "&amp;" "&lt;" "&gt;" "&quot;" "&apos;"))
[ "PUBLIC" "SYSTEM" ] @keyword
(SystemLiteral (URI) @markup.link)
[
  "<?" "?>"
  "<!" ">"
  "<![" "]]>"
] @punctuation.delimiter
[ "(" ")" "[" ] @punctuation.bracket
[ "\"" "'" ] @punctuation.delimiter
[ "," "|" "=" ] @operator
