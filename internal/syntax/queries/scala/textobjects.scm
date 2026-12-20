; From Mitos, under the Mozilla Public License 2.0, without comments.
(function_definition
  body: (_) @function.inside) @function.around
(lambda_expression
  (_) @function.inside) @function.around
(colon_argument
  (_) @function.inside) @function.around
(object_definition
  body: (_)? @class.inside) @class.around
(class_definition
  body: (_)? @class.inside) @class.around
(trait_definition
  body: (_)? @class.inside) @class.around
(type_definition) @class.around
(enum_case_definitions) @class.around
(enum_definition
  body: (_)? @class.inside) @class.around
(parameters
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(class_parameters
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(parameter_types
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(bindings
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(type_parameters
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(arguments
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(type_arguments
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
[
  (comment)
  (block_comment)
] @comment.inside
[
  (comment)
  (block_comment)
] @comment.around
