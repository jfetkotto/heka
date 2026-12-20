; From Mitos, under the Mozilla Public License 2.0, without comments.
(global_function
  body: (_) @function.inside) @function.around
(init_function
  body: (_) @function.inside) @function.around
(bounced_function
  body: (_) @function.inside) @function.around
(receive_function
  body: (_) @function.inside) @function.around
(external_function
  body: (_) @function.inside) @function.around
(storage_function
  body: (_) @function.inside) @function.around
(struct
  body: (_) @class.inside) @class.around
(message
  body: (_) @class.inside) @class.around
(contract
  body: (_) @class.inside) @class.around
(trait
  body: (_) @class.inside) @class.around
(parameter_list
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(argument_list
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(instance_argument_list
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(comment) @comment.inside
(comment)+ @comment.around
