; From Mitos, under the Mozilla Public License 2.0, without comments.
(comment) @comment.inside
(comment)+ @comment.around
(function_arguments
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(attribute
  (_) @entry.inside) @entry.around
(tuple
  (_) @entry.around)
