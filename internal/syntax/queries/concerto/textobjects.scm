; From Mitos, under the Mozilla Public License 2.0, without comments.
(concept_declaration
  (class_body
    .
    "{"
    _+ @class.inside
    "}")) @class.around
(asset_declaration
  (class_body
    .
    "{"
    _+ @class.inside
    "}")) @class.around
(participant_declaration
  (class_body
    .
    "{"
    _+ @class.inside
    "}")) @class.around
(transaction_declaration
  (class_body
    .
    "{"
    _+ @class.inside
    "}")) @class.around
(event_declaration
  (class_body
    .
    "{"
    _+ @class.inside
    "}")) @class.around
(enum_declaration
  (enum_body
    .
    "{"
    _+ @class.inside
    "}")) @class.around
(map_declaration
  (map_body
    .
    "{"
    _+ @class.inside
    "}")) @class.around
(scalar_declaration) @class.around
(line_comment) @comment.inside
(block_comment) @comment.inside
(line_comment) @comment.around
(block_comment) @comment.around
(string_field) @parameter.inside
(boolean_field) @parameter.inside
(datetime_field) @parameter.inside
(integer_field) @parameter.inside
(long_field) @parameter.inside
(double_field) @parameter.inside
(object_field) @parameter.inside
(relationship_field) @parameter.inside
(enum_property) @parameter.inside
(map_key_type) @parameter.inside
(map_value_type) @parameter.inside
