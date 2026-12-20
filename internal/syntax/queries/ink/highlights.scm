; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable
(return
  "return" @keyword.control.return)
(global
  [
    "VAR"
    "CONST"
  ] @keyword.storage.type
  "=" @operator)
(temp_def
  "temp" @keyword
  name: (identifier) @variable.other.member)
(include
  "INCLUDE" @keyword.control.import
  (path) @string.special.path)
(external
  "EXTERNAL" @keyword
  (identifier) @function)
(todo_comment
  "TODO" @keyword
  ":" @comment) @comment
(code
  "~" @keyword.directive)
(binary
  "+" @operator)
(binary
  "-" @operator)
(binary
  "*" @operator)
(binary
  "/" @operator)
(binary
  "?" @operator)
(binary
  "!?" @operator)
(binary
  "^" @operator)
(binary
  "==" @operator)
(binary
  "!=" @operator)
(binary
  "||" @operator)
(binary
  "&&" @operator)
(binary
  "<=" @operator)
(binary
  ">=" @operator)
(binary
  "<" @operator)
(binary
  ">" @operator)
(binary
  "%" @operator)
(binary
  "and" @keyword.operator)
(binary
  "or" @keyword.operator)
(binary
  "has" @keyword.operator)
(binary
  "hasnt" @keyword.operator)
(binary
  "mod" @keyword.operator)
(postfix
  "++" @operator)
(postfix
  "--" @operator)
(unary
  "!" @operator)
(unary
  "-" @operator)
(unary
  "not" @keyword.operator)
(assignment
  [
    "="
    "+="
    "-="
  ] @operator)
(choice_only
  [
    "["
    "]"
  ] @punctuation.bracket)
(label
  [
    "("
    ")"
  ] @punctuation.bracket
  name: (_) @label)
[
  "{"
  "}"
] @punctuation.bracket
[
  ","
  "|"
  ":"
] @punctuation.delimiter
(call
  (identifier) @function)
(call
  (identifier) @function.builtin
  (#any-of? @function.builtin
    "LIST_VALUE" "LIST_COUNT" "LIST_MIN" "LIST_MAX" "LIST_RANDOM" "LIST_RANGE" "LIST_INVERT"
    "CHOICE_COUNT" "TURNS" "TURNS_SINCE" "LIST_FOO" "SEED_RANDOM"))
(call
  [
    "("
    ")"
  ] @punctuation.bracket)
(knot
  "==" @markup.heading.1
  (identifier) @label)
(knot
  "function" @keyword.function
  (identifier) @function)
(stitch
  "=" @markup.heading.2
  (identifier) @label)
(choice_mark) @markup.list.numbered
(gather_mark) @markup.list.unnumbered
(cond_arm
  "-" @keyword.control.conditional)
(alt_arm
  "-" @keyword.control.repeat)
(else) @constant.builtin
(list
  "LIST" @keyword.storage.type
  (identifier) @type.enum
  "=" @operator)
(list_value_def
  (identifier) @type.enum.variant)
(list_values
  (identifier) @type.enum.variant)
(list_values
  (qualified_name
    .
    (identifier) @type.enum
    (identifier) @type.enum.variant))
(glue) @keyword
[
  "->"
  "->->"
  "<-"
] @keyword.control
(divert
  (identifier) @label)
(divert
  (identifier) @constant.builtin
  (#any-of? @constant.builtin "END" "DONE"))
(divert
  (call
    (identifier) @label))
(divert
  (call
    (qualified_name
      (identifier) @label)))
(thread
  [
    (identifier)
    (call)
  ] @label)
(params
  [
    "("
    ")"
  ] @punctuation.bracket)
(param
  "ref"? @keyword.storage.modifier
  value: [
    (identifier) @variable.parameter
    (divert
      (identifier) @variable.parameter)
  ]?)
(multiline_alternatives
  [
    "shuffle"
    "stopping"
    "cycle"
    "once"
  ] @keyword.control.repeat)
(alternatives
  [
    "&"
    "$"
    "~"
    "!"
  ] @keyword.control.repeat)
(line_comment) @comment.line
(block_comment) @comment.block
(qualified_name
  "." @punctuation.delimiter)
(string) @string
(number) @constant.numeric
(boolean) @constant.builtin.boolean
(tag
  "#" @punctuation.special) @tag
