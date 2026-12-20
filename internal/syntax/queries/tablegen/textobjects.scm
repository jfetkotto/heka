; From Mitos, under the Mozilla Public License 2.0, without comments.
(class
  body: (_) @class.inside) @class.around
(multiclass
  body: (_) @class.inside) @class.around
(_
  argument: _ @parameter.inside)
[
  (comment)
  (multiline_comment)
] @comment.inside
(comment)+ @comment.around
(multiline_comment) @comment.around
