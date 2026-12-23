; From Mitos, under the Mozilla Public License 2.0.
(model_declaration
  (statement_block) @class.inside) @class.around

(call_expression
  (arguments
    (_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)

(column_declaration) @entry.around

((_) @entry.around (#has-parent? @entry.around array))

(assignment_expression
  (_) @entry.inside) @entry.around

(developer_comment) @comment.inside

(developer_comment) @comment.around
