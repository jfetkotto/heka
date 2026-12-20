(function_definition
  body: (compound_statement "{" @function.open "}" @function.close)) @function.around
(command argument: (_) @parameter.around)
(array (_) @entry.around)
(case_item) @entry.around
(comment) @comment.around
