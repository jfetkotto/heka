; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 10 patterns, for nodes that the grammar heka uses does not have.
(struct_item
  body: (_) @class.inside) @class.around
(enum_item
  body: (_) @class.inside) @class.around
(trait_item
  body: (_) @class.inside) @class.around
(impl_item
  body: (_) @class.inside) @class.around
(type_parameters
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(type_arguments
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(arguments
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(field_initializer_list
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(tuple_expression
  (_) @entry.around)
(tuple_pattern
  (_) @entry.around)
(enum_variant) @entry.around
(field_declaration
  (_) @entry.inside) @entry.around
(field_initializer
  (_) @entry.inside) @entry.around
(shorthand_field_initializer) @entry.around
