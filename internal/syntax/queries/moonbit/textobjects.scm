; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 6 patterns, for nodes that the grammar heka uses does not have.
(function_definition
  ("fn"
    (block_expression) @function.inside)
  (#offset! @function.inside 0 1 0 -1)) @function.around
(function_definition
  (external_source
    (_) @function.inside) .) @function.around
(trait_method_declaration) @function.around
(impl_definition
  ("impl"
    (block_expression) @function.inside)
  (#offset! @function.inside 0 1 0 -1)) @function.around
(test_definition
  ("test"
    (block_expression) @test.inside)
  (#offset! @test.inside 0 1 0 -1)) @test.around
(struct_definition) @class.around
(enum_definition) @class.around
(trait_definition) @class.around
(type_definition) @class.around
(comment) @comment.around
(block_comment) @comment.around
