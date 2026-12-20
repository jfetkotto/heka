; From Mitos, under the Mozilla Public License 2.0, without comments.
(function_definition
  body: (_) @function.inside) @function.around
(function_parameter_list
  (function_parameter_list_item) @parameter.inside)
(parameter_list
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(comment) @comment.inside
(comment)+ @comment.around
(array
  (_) @entry.around)
(main_block
  (block) @function.inside) @function.around
