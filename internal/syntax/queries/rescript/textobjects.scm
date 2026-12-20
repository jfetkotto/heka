; From Mitos, under the Mozilla Public License 2.0, without comments.
(module_binding
  definition: (_) @class.inside) @class.around
(block
  (_) @function.inside) @function.around
(function
  body: (_) @function.inside) @function.around
(call_expression
  arguments: (_) @parameter.inside) @parameter.around
[
  (comment)
  (comment)
] @comment.inside
[
  (comment)
  (comment)
]+ @comment.around
(function
  parameter: (_) @parameter.inside @parameter.around)
(formal_parameters
  ","
  .
  (_) @parameter.inside @parameter.around)
(formal_parameters
  .
  (_) @parameter.inside
  .
  ","? @parameter.around)
(arguments
  "," @_arguments_start
  .
  (_) @parameter.inside @parameter.around)
(arguments
  .
  (_) @parameter.inside
  .
  ","? @parameter.around)
(function_type_parameters
  ","
  .
  (_) @parameter.inside @parameter.around)
(function_type_parameters
  .
  (_) @parameter.inside
  .
  ","? @parameter.around)
(functor_parameters
  ","
  .
  (_) @parameter.inside @parameter.around)
(functor_parameters
  .
  (_) @parameter.inside
  .
  ","? @parameter.around)
(type_parameters
  ","
  .
  (_) @parameter.inside @parameter.around)
(type_parameters
  .
  (_) @parameter.inside
  .
  ","? @parameter.around)
(type_arguments
  ","
  .
  (_) @parameter.inside @parameter.around)
(type_arguments
  .
  (_) @parameter.inside
  .
  ","? @parameter.around)
(decorator_arguments
  ","
  .
  (_) @parameter.inside @parameter.around)
(decorator_arguments
  .
  (_) @parameter.inside
  .
  ","? @parameter.around)
(variant_parameters
  ","
  .
  (_) @parameter.inside @parameter.around)
(variant_parameters
  .
  (_) @parameter.inside
  .
  ","? @parameter.around)
(polyvar_parameters
  ","
  .
  (_) @parameter.inside @parameter.around)
(polyvar_parameters
  .
  (_) @parameter.inside
  .
  ","? @parameter.around)
