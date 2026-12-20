; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable
[
  "include"
  "cpp_include"
] @keyword
(function_definition
  (identifier) @function.definition)
(field
  (identifier) @variable.other.member)
(function_definition
  (parameters
    (parameter
      (identifier) @variable.parameter)))
(throws
  (parameters
    (parameter
      (identifier) @keyword.control.exception)))
(typedef_identifier) @type
(struct_definition
  "struct"
  (identifier) @type)
(union_definition
  "union"
  (identifier) @type)
(exception_definition
  "exception"
  (identifier) @type)
(service_definition
  "service"
  (identifier) @type)
(interaction_definition
  "interaction"
  (identifier) @type)
(type
  type: (identifier) @type)
(definition_type
  type: (identifier) @type)
(const_definition
  (identifier) @constant)
(enum_definition
  "enum"
  .
  (identifier) @type
  "{"
  (identifier) @constant
  "}")
(primitive) @type.builtin
[
  "list"
  "map"
  "set"
  "sink"
  "stream"
  "void"
] @type.builtin
(namespace_declaration
  (namespace_scope) @tag
  [
    (namespace) @namespace
    (_
      (identifier) @namespace)
  ])
(annotation_definition
  (annotation_identifier
    (identifier) @attribute))
(fb_annotation_definition
  "@" @attribute
  (annotation_identifier
    (identifier) @attribute)
  (identifier)? @attribute)
(namespace_uri
  (string) @attribute)
[
  "="
  "&"
] @operator
"throws" @keyword.control.exception
[
  "enum"
  "exception"
  "extends"
  "interaction"
  "namespace"
  "senum"
  "service"
  "struct"
  "typedef"
  "union"
  "uri"
] @keyword
[
  "cocoa_prefix"
  "cpp_namespace"
  "csharp_namespace"
  "delphi_namespace"
  "java_package"
  "perl_package"
  "php_namespace"
  "py_module"
  "ruby_namespace"
  "smalltalk_category"
  "smalltalk_prefix"
  "xsd_all"
  "xsd_attrs"
  "xsd_namespace"
  "xsd_nillable"
  "xsd_optional"
] @keyword
[
  "package"
  "performs"
] @keyword
[
  "async"
  "oneway"
] @keyword
[
  "client"
  "const"
  "idempotent"
  "optional"
  "permanent"
  "readonly"
  "required"
  "safe"
  "server"
  "stateful"
  "transient"
] @keyword.directive
(string) @string
(escape_sequence) @constant.character.escape
(namespace_uri
  (string) @string.special)
(number) @constant.numeric.integer
(double) @constant.numeric.float
(boolean) @constant.builtin.boolean
(typedef_identifier) @type.definition
"*" @punctuation.special
[
  "{"
  "}"
] @punctuation.bracket
[
  "("
  ")"
] @punctuation.bracket
[
  "["
  "]"
] @punctuation.bracket
[
  "<"
  ">"
] @punctuation.bracket
[
  "."
  ","
  ";"
  ":"
] @punctuation.delimiter
(comment) @comment
