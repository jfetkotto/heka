; From Mitos, under the Mozilla Public License 2.0.
(message_field
  (_) @entry.inside) @entry.around

(scalar_field
  (_) @entry.inside) @entry.around

((_) @entry.around (#has-parent? @entry.around message_list scalar_list))

