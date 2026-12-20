; From Mitos, under the Mozilla Public License 2.0, without comments.
(private_function
  (function_signature)
  (_) @function.inside) @function.around
(read_only_function
  (function_signature)
  (_) @function.inside) @function.around
(public_function
  (function_signature)
  (_) @function.inside) @function.around
(function_signature
  (function_parameter) @parameter.inside @parameter.around)
(comment) @comment.inside
(comment)+ @comment.around
(local_binding) @entry.inside @entry.around
