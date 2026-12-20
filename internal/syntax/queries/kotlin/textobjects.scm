; From Mitos, under the Mozilla Public License 2.0, without comments.
(function_declaration
  (function_body)? @function.inside) @function.around
(secondary_constructor) @function.around
(class_declaration
  (class_body)? @class.inside) @class.around
(class_declaration
  (enum_class_body) @class.inside) @class.around
[
  (line_comment)
  (multiline_comment)
] @comment.inside
(line_comment)+ @comment.around
(multiline_comment) @comment.around
(enum_entry) @entry.around
(lambda_literal) @entry.around
(property_declaration) @entry.around
(object_declaration) @entry.around
(assignment) @entry.around
(function_value_parameters
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(primary_constructor
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(function_type_parameters
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(value_arguments
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
(lambda_parameters
  ((_) @parameter.inside
    .
    ","? @parameter.around) @parameter.around)
