; From Mitos, under the Mozilla Public License 2.0, without comments.
(comment) @comment.inside
(comment)+ @comment.around
(ui_object_definition
  initializer: (_) @class.inside) @class.around
(ui_binding
  name: (identifier) @parameter.inside) @parameter.around
(ui_property
  (_)+ @parameter.inside
  ":") @parameter.around
(function_declaration
  body: (_) @function.inside) @function.around
(arrow_function
  body: (_) @function.inside) @function.around
((ui_binding
  name: (identifier) @_name
  value: (_) @function.around @function.inside)
  (#match? @_name "^on[A-Z].*"))
(statement_block
  (expression_statement)* @function.inside) @function.around
(ui_object_array
  ((_) @entry.inside
    .
    ","? @entry.around) @entry.around)
(array
  ((_) @entry.inside
    .
    ","? @entry.around) @entry.around)
((ui_object_definition
  type_name: (identifier) @_name
  initializer: (_) @test.inside) @test.around
  (#eq? @_name "TestCase"))
