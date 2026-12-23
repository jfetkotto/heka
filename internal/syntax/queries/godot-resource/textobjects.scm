; From Mitos, under the Mozilla Public License 2.0.
(section
  (identifier)
  (_)
  (property) @class.inside) @class.around

(attribute
  (identifier)
  (_) @parameter.inside) @parameter.around

(property
  (path)
  (_) @entry.inside) @entry.around

(pair
  (_) @entry.inside) @entry.around

((_) @entry.around (#has-parent? @entry.around array))

(comment) @comment.inside

(comment) @comment.around
