; From Mitos, under the Mozilla Public License 2.0, without comments.
(func_def
  name: (identifier)
  (block) @function.inside) @function.around
(param_list
  (_) @parameter.inside) @parameter.around
(args
  (_) @parameter.inside) @parameter.around
(comment) @comment.inside
(comment)+ @comment.around
