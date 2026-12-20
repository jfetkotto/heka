; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable
[
  "DIM"
  "IF"
  "THEN"
  "ELSE"
  "END IF"
  "WHILE"
  "WEND"
  "FOR"
  "TO"
  "STEP"
  "NEXT"
  "DO"
  "LOOP"
  "UNTIL"
  "SUB"
  "END SUB"
  "FUNCTION"
  "END FUNCTION"
  "RETURN"
  "PRINT"
  "INPUT"
  "SLEEP"
  "AS"
] @keyword
[
  "AND"
  "OR"
  "NOT"
  "MOD"
] @keyword.operator
[
  "INTEGER"
  "LONG"
  "SINGLE"
  "DOUBLE"
  "STRING"
  "BYTE"
] @type
(type_identifier) @type
(sub_declaration
  name: (identifier) @function)
(function_declaration
  name: (identifier) @function.definition)
(call_expression
  function: (identifier) @function.call)
((identifier) @function.builtin
  (#match? @function.builtin
    "^(?i)(ABS|SIN|COS|TAN|SQR|LEN|VAL|ASC|CHR|LEFT|RIGHT|MID|STR|INT|RND|INSTR|UCASE|LCASE|LTRIM|RTRIM|SPACE|TIME|DATE|TIMER)$"))
(number_literal) @constant.numeric
(string_literal) @string
(comment) @comment
[
  "="
  "+"
  "-"
  "*"
  "/"
  "^"
  "<>"
  "<"
  ">"
  "<="
  ">="
] @operator
[
  "("
  ")"
] @punctuation.bracket
[
  ","
  ";"
] @punctuation.delimiter
