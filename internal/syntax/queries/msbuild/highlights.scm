; From the grammar xml, under its licence, with the names of scopes changed.
(EncName) @string.special
(VersionNum) @constant.numeric
(PI) @embedded
(EntityRef) @constant
(CharRef) @constant
(PEReference) @constant
(PubidLiteral) @string.special
(CharData) @markup
(Comment) @comment
(ERROR) @_error
"xml" @keyword
[ "version" "encoding" "standalone" ] @variable.other.member
[ "yes" "no" ] @constant.builtin.boolean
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
(XmlModelPI "xml-model" @keyword)
(StyleSheetPI "xml-stylesheet" @keyword)
(PseudoAtt (Name) @variable.other.member)
(PseudoAtt (PseudoAttValue) @string)
(doctypedecl "DOCTYPE" @keyword)
(doctypedecl (Name) @type)
(STag (Name) @tag)
(ETag (Name) @tag)
(EmptyElemTag (Name) @tag)
(Attribute (Name) @variable.other.member)
(Attribute (AttValue) @string)
[
 "<?" "?>"
 "<!" "]]>"
 "<" ">"
 "</" "/>"
] @punctuation.delimiter
[ "(" ")" "[" "]" ] @punctuation.bracket
[ "\"" "'" ] @punctuation.delimiter
[ "," "|" "=" ] @operator
(CDSect
  (CDStart) @markup.heading
  (CData) @markup.raw
  "]]>" @markup.heading)
