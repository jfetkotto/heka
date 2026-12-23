; From Mitos, under the Mozilla Public License 2.0.
; Changed: 4 patterns, for nodes that the grammar heka uses does not have.
[(class_def
    [(comment) (expressions)]* @class.inside) (struct_def
    [(comment) (expressions)]* @class.inside) (module_def
    [(comment) (expressions)]* @class.inside) (enum_def
    [(comment) (expressions)]* @class.inside)] @class.around
(param_list
  ([(param) (splat_param) (double_splat_param) (block_param)] @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(comment) @comment.inside
(comment) @comment.around
((_) @entry.around (#has-parent? @entry.around array))
