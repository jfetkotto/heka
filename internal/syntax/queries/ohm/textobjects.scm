; From Mitos, under the Mozilla Public License 2.0, without comments.
(rule
  body: (_) @function.inside) @function.around
(grammar
  body: (_) @class.inside) @class.around
(formals
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(rule_body
  ((_) @parameter.inside
    .
    "|"? @parameter.around) @parameter.around)
(params
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(alt
  ((_) @parameter.inside
    .
    "|"? @parameter.around) @parameter.around)
(multiline_comment)+ @comment.inside
(singleline_comment)+ @comment.inside
(multiline_comment)+ @comment.around
(singleline_comment)+ @comment.around
