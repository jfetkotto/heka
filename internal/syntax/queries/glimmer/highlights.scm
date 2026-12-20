; From Mitos, under the Mozilla Public License 2.0, without comments.
((tag_name) @tag
  (#match? @tag "^(:)?[a-z]"))
((tag_name) @constructor
  (#match? @constructor "^[A-Z]"))
(attribute_name) @attribute
(string_literal) @string
(number_literal) @constant.numeric.integer
(boolean_literal) @constant.builtin.boolean
(concat_statement) @string
(block_statement_start) @punctuation.delimiter
(block_statement_end) @punctuation.delimiter
(block_statement_start
  path: (identifier) @keyword.control.conditional)
(block_statement_end
  path: (identifier) @keyword.control.conditional)
((mustache_statement
  (identifier) @keyword.control.conditional)
  (#eq? @keyword.control.conditional "else"))
(mustache_statement) @punctuation.delimiter
((mustache_statement
  [
    (path_expression
      (identifier) @variable)
    (identifier) @variable
  ])
  (#not-any-of? @variable "yield" "outlet" "this" "else"))
((block_statement_start
  argument: [
    (path_expression
      (identifier) @variable)
    (identifier) @variable
  ])
  (#not-eq? @variable "this"))
(block_params
  (identifier) @variable)
((helper_invocation
  argument: [
    (path_expression
      (identifier) @variable)
    (identifier) @variable
  ])
  (#not-eq? @variable "this"))
((identifier) @variable.builtin
  (#eq? @variable.builtin "this"))
((mustache_statement
  (identifier) @keyword.control.return)
  (#any-of? @keyword.control.return "yield" "outlet"))
((helper_invocation
  helper: [
    (path_expression
      (identifier) @function)
    (identifier) @function
  ])
  (#not-any-of? @function "if" "yield"))
((helper_invocation
  helper: (identifier) @keyword.control.conditional)
  (#any-of? @keyword.control.conditional "if" "yield"))
(hash_pair
  key: (identifier) @variable)
(hash_pair
  value: (identifier) @variable)
(hash_pair
  [
    (path_expression
      (identifier) @variable)
    (identifier) @variable
  ])
(comment_statement) @comment
(attribute_node
  "=" @operator)
(block_params
  "as" @keyword.control)
(block_params
  "|" @operator)
[
  "<"
  ">"
  "</"
  "/>"
] @punctuation.delimiter
