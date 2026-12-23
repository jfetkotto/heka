(function_definition
  body: (compound_statement "{" @function.open "}" @function.close)) @function.around
(command argument: (_) @parameter.around)
((_) @entry.around (#has-parent? @entry.around array))
(case_item) @entry.around
(comment) @comment.around
