; From Mitos, under the Mozilla Public License 2.0, without comments.
(comment) @comment.inside
[
  (data)
  (type)
  (newtype)
] @class.around
((signature)?
  (function
    rhs: (_) @function.inside)) @function.around
(exp_lambda) @function.around
(data
  (type_variable) @parameter.inside)
(patterns
  (_) @parameter.inside)
