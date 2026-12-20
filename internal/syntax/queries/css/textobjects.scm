; From Mitos, under the Mozilla Public License 2.0, without comments.
(rule_set) @function.around
(rule_set
  (block) @function.inside)
(keyframe_block_list) @function.around
(keyframe_block
  (block) @function.inside)
(media_statement) @class.around
(media_statement
  (block) @class.inside)
(declaration) @entry.around
(declaration
  ":"
  (_) @entry.inside)
(comment) @comment.inside
(comment)+ @comment.around
