; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  "PRINT"
  "LET"
  "IF"
  "THEN"
  "GOTO"
  "GOSUB"
  "RETURN"
  "FOR"
  "TO"
  "STEP"
  "NEXT"
  "INPUT"
  "END"
  "REM"
  "DATA"
  "READ"
  "DIM"
] @keyword
[
  "AND"
  "and"
  "OR"
  "or"
  "NOT"
] @keyword.operator
(comment) @comment
(rem_statement) @comment
(function_call) @function
(line_number) @constant.numeric
(number) @constant.numeric
(string) @string
[
  "="
  "<>"
  "<"
  ">"
  "<="
  ">="
  "+"
  "-"
  "*"
  "/"
  "^"
] @operator
[
  "("
  ")"
] @punctuation.bracket
[
  ","
  ";"
] @punctuation.delimiter
(identifier) @variable
