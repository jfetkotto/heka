; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 1 patterns, for nodes that the grammar heka uses does not have.
(function_definition
  body: (block)? @function.inside) @function.around
(struct_definition
  body: (block)? @class.inside) @class.around
(parameters
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(argument_list
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(comment) @comment.inside
(comment)+ @comment.around
((function_definition
  name: (identifier) @_name
  body: (block)? @test.inside) @test.around
  (#match? @_name "^test_"))
(list
  (_) @entry.around)
(tuple
  (_) @entry.around)
(set
  (_) @entry.around)
(pair
  (_) @entry.inside) @entry.around
(trait_definition
  body: (block)? @class.inside) @class.around
(extension_definition
  body: (block)? @class.inside) @class.around
