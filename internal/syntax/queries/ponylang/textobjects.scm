; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  (line_comment)
  (block_comment)
] @comment.inside
(line_comment)+ @comment.around
(block_comment) @comment.around
(entity
  members: (members)? @class.inside) @class.around
(object
  members: (members)? @class.inside) @class.around
(method
  body: (block)? @function.inside) @function.around
(behavior
  body: (block)? @function.inside) @function.around
(constructor
  body: (block)? @function.inside) @function.around
(lambda
  body: (block)? @function.inside) @function.around
(params
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(lambda
  params: ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(typeargs
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(typeparams
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(arguments
  positional: (positional_args
    ((_) @parameter.inside
      .
      ","? @parameter.around)? @parameter.around)
  named: (named_args
    ((_) @parameter.inside
      .
      ","? @parameter.around)? @parameter.around))
((entity
  provides: (type
    (nominal_type
      name: (identifier) @_provides))
  members: (members) @test.inside) @test.around
  (#eq? @_provides "UnitTest"))
