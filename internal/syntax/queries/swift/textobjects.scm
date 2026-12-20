; From Mitos, under the Mozilla Public License 2.0, without comments.
(class_declaration
  body: (_) @class.inside) @class.around
(protocol_declaration
  body: (_) @class.inside) @class.around
(function_declaration
  body: (_) @function.inside) @function.around
(init_declaration
  body: (_) @function.inside) @function.around
(deinit_declaration
  body: (_) @function.inside) @function.around
(subscript_declaration
  (computed_property) @function.inside) @function.around
(lambda_literal
  (statements)? @function.inside) @function.around
(parameter
  (_) @parameter.inside) @parameter.around
(lambda_parameter
  (_) @parameter.inside) @parameter.around
(value_argument
  (_) @parameter.inside) @parameter.around
[
  (comment)
  (multiline_comment)
] @comment.inside
(comment)+ @comment.around
(multiline_comment) @comment.around
