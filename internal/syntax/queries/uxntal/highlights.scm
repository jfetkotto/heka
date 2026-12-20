; From the grammar uxntal, under its licence, with the names of scopes changed.
(identifier) @variable
(opcode) @keyword
(raw_ascii) @string
(number) @constant.numeric
(include
  "~" @keyword.control.import
  _ @markup.link.url @string.special)
(macro
  "%"
  (identifier) @function.macro)
((identifier) @function.macro
  (#lua-match? @function.macro "^[a-z]?[0-9]*[A-Z-_]+$"))
(rune
  . rune_start: (rune_char ",")
  . (identifier) @function)
(rune
  . rune_start: (rune_char ";")
  . (identifier) @function)
((identifier) @function
  (#lua-match? @function "^:"))
(label
  "@" @string.special.symbol
  (identifier) @function)
(sublabel_reference
  (identifier) @namespace
  "/" @punctuation.delimiter
  (identifier) @label)
((identifier) @keyword.control.repeat
  (#eq? @keyword.control.repeat "while"))
(hex_literal
  "#" @string.special.symbol
  (hex_lit_value) @string.special)
[ "{" "}" ] @punctuation.bracket
[ "[" "]" ] @punctuation.bracket
[
  "%"
  "|"
  "$"
  ","
  "_"
  "."
  "-"
  ";"
  "="
  "!"
  "?"
  "&"
] @punctuation.special
(comment) @comment @_spell
