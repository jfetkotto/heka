; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  "$c"
  "$v"
  "$d"
  "$f"
  "$e"
  "$a"
  "$p"
  "$="
] @keyword
[
  "${"
  "$}"
] @punctuation.bracket
[
  "$["
  "$]"
] @keyword.control.import
"$." @punctuation.delimiter
[
  "|-"
  "wff"
  "setvar"
  "class"
] @type.builtin
(floating_stmt
  (label) @function)
(essential_stmt
  (label) @function)
(axiom_stmt
  (label) @function)
(provable_stmt
  (label) @function)
(typecode) @type
(constant_stmt
  (constant) @constant)
(variable_stmt
  (variable) @variable)
(mathsymbol) @variable
(uncompressed_proof
  (label) @function)
(compressed_proof
  (label) @function)
(compressed_proof_block) @string
(comment) @comment.block
"(" @punctuation.bracket
")" @punctuation.bracket
(filename) @string.special.path
