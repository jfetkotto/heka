; From Mitos, under the Mozilla Public License 2.0, without comments.
(comment) @comment.inside
(comment)+ @comment.around
(function_definition
  body: (_) @function.inside) @function.around
(parameters
  ((_) @parameter.inside
    .
    (comma)? @parameter.around) @parameter.around)
(arguments
  ((_) @parameter.inside
    .
    (comma)? @parameter.around) @parameter.around)
