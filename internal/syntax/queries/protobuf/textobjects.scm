; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 1 patterns, for nodes that the grammar heka uses does not have.
(message
  (message_body) @class.inside) @class.around
(enum
  (enum_body) @class.inside) @class.around
(rpc
  (message_or_enum_type) @parameter.inside) @function.inside
(rpc
  (message_or_enum_type) @parameter.around) @function.around
(comment) @comment.inside
(comment)+ @comment.around
