; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 3 patterns, for nodes that the grammar heka uses does not have.
(function_declaration) @function.around
(function_declaration
  body: (_) @function.inside)
(parameter) @parameter.around
(comment) @comment.inside
(comment)+ @comment.around
(type_declaration) @class.around
