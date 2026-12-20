; From Mitos, under the Mozilla Public License 2.0, without comments.
(constructor_decl) @function.around
(function_decl) @function.around
(predicate_decl) @function.around
(parameter_list
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(argument_list
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(comment) @comment.inside
(comment) @comment.around
