; From Mitos, under the Mozilla Public License 2.0, without comments.
(((unqualifiedAccessExpr
  (identifier) @methodName
  (argumentList
    (slStringLiteralExpr
      (slStringLiteralPart) @injection.content)))
  (#set! injection.language "regex"))
  (#eq? @methodName "Regex"))
((lineComment) @injection.content
  (#set! injection.language "comment"))
((blockComment) @injection.content
  (#set! injection.language "comment"))
((docComment) @injection.content
  (#set! injection.language "markdown"))
