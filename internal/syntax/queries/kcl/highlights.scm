; From Mitos, under the Mozilla Public License 2.0, without comments.
"fn" @keyword.function
"return" @keyword.control.return
"import" @keyword.control.import
"export" @keyword.control.import
[
  "if"
  "else"
] @keyword.control.conditional
(identifier) @variable
(type_name
  (identifier) @type) @type
(fn_call
  callee: (identifier) @function
  (labeledArg
    label: (identifier) @variable.parameter))
(binary_operator) @operator
(prefix_operator) @operator
"(" @punctuation.bracket
")" @punctuation.bracket
"[" @punctuation.bracket
"]" @punctuation.bracket
"{" @punctuation.bracket
"}" @punctuation.bracket
"," @punctuation.delimiter
(boolean) @constant.builtin.boolean
(string) @string
(number) @constant.numeric
(shebang) @keyword.directive
(comment) @comment
