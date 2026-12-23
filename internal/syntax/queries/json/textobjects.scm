(pair) @entry.around
((_) @entry.around (#has-parent? @entry.around array))
(object "{" @block.open "}" @block.close) @block.around
(array "[" @block.open "]" @block.close) @block.around
