; From Mitos, under the Mozilla Public License 2.0.
(comment) @comment.inside

(comment) @comment.around

(pair
  (_) @entry.inside) @entry.around

((_) @entry.around (#has-parent? @entry.around array))
