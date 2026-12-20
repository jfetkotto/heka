; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 1 patterns, for nodes that the grammar heka uses does not have.
(class
  body: (_) @class.inside) @class.around
(multiclass
  body: (_) @class.inside) @class.around
[
  (comment)
  (multiline_comment)
] @comment.inside
(comment)+ @comment.around
(multiline_comment) @comment.around
