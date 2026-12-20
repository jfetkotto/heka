; From Mitos, under the Mozilla Public License 2.0, without comments.
(anon_fun_expr
  (expr_body) @function.inside) @function.around
(value_declaration
  body: (expr_body
    (anon_fun_expr))) @function.around
(argument_patterns
  ((_) @parameter.inside @parameter.around
    .
    ","? @parameter.around))
(function_type
  param: ([
    (_)
    "*"
  ] @parameter.inside @parameter.around
    .
    ","? @parameter.around))
(function_call_pnc_expr
  args: ((_) @parameter.inside @parameter.around
    .
    ","? @parameter.around))
(function_call_pnc_expr
  args: (parenthesized_expr
    (expr_body) @parameter.inside))
[
  (annotation_type_def)
  (alias_type_def)
  (opaque_type_def)
  (nominal_type_def)
] @class.inside @class.around
(expect
  (expr_body) @test.inside) @test.around
(line_comment) @comment.around
(doc_comment) @comment.around
