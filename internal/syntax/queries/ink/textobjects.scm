; From Mitos, under the Mozilla Public License 2.0.
(knot_block
  (knot
    function: _) @function.open) @function.around

(knot_block
  (knot
    !function) @class.open) @class.around

(stitch_block
  (stitch) @class.open) @class.around

(params
  ((param) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)

(args
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)

(line_comment) @comment.inside

(line_comment) @comment.around

(block_comment) @comment.inside @comment.around

((list_value_def) @entry.inside
  .
  ","? @entry.around) @entry.around
