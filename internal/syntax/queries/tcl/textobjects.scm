(procedure
  body: (braced_word "{" @function.open "}" @function.close)) @function.around
(argument) @parameter.around
(braced_word "{" @block.open "}" @block.close) @block.around
(comment) @comment.around
