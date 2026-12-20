; From Mitos, under the Mozilla Public License 2.0, without comments.
(function_declaration
  body: (_) @function.inside) @function.around
(test_declaration
  (_)
  (block) @test.inside) @test.around
(variable_declaration
  (identifier)
  (struct_declaration
    (_) @class.inside)) @class.around
(variable_declaration
  (identifier)
  (enum_declaration
    (_) @class.inside)) @class.around
(variable_declaration
  (identifier)
  (enum_declaration
    (_) @class.inside)) @class.around
(parameters
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(arguments
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(comment) @comment.inside
(comment)+ @comment.around
