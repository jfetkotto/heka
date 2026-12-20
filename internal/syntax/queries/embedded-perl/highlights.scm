; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  (comment_tag)
  (line_comment)
] @comment
(code_tag
  "<%" @keyword.directive)
(expression_tag
  "<%=" @keyword.directive)
(raw_expression_tag
  "<%==" @keyword.directive)
(comment_tag
  "<%#" @keyword.directive)
(line_code
  "%" @keyword.directive)
(line_expression
  "%=" @keyword.directive)
(line_raw_expression
  "%==" @keyword.directive)
(line_comment
  "%#" @keyword.directive)
(line_escaped_percent
  "%%" @constant.character.escape)
(escaped_open_tag) @constant.character.escape
(tag_close
  "%>" @keyword.directive)
(tag_close
  "=" @keyword.directive
  "%>" @keyword.directive)
