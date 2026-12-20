; From Mitos, under the Mozilla Public License 2.0, without comments.
(value_definition) @function.around
(value_definition
  (let_binding
    body: (_) @function.inside))
(fun_expression
  body: (_) @function.inside) @function.around
(function_expression) @function.around
(method_definition
  body: (_) @function.inside) @function.around
(type_definition) @class.around
(type_definition
  (type_binding
    body: (_) @class.inside))
(module_definition) @class.around
(module_definition
  (module_binding
    body: (_) @class.inside))
(parameter) @parameter.around
(parameter
  pattern: (_) @parameter.inside)
(comment) @comment.inside
(comment)+ @comment.around
