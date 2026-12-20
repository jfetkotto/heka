; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  "module"
  "using"
  "single"
  "multi"
  "link"
  "property"
  "constraint"
  "tuple"
  "annotation"
  "abstract"
  "scalar"
  "type"
  "required"
  "optional"
  "extension"
  "function"
] @keyword
(identifier) @variable
(modifier) @keyword
"extending" @keyword
(module
  name: (identifier) @namespace)
(object_type
  name: (identifier) @type)
(comment) @comment
(property
  name: (identifier) @variable.other.member)
(string) @string
(edgeql_fragment) @string
(type
  (identifier) @type)
[
  "str"
  "bool"
  "int16"
  "int32"
  "int64"
  "float32"
  "float64"
  "bigint"
  "decimal"
  "json"
  "uuid"
  "bytes"
  "datetime"
  "duration"
  "sequence"
  "anytype"
] @type.builtin
(true) @constant.builtin.boolean
(false) @constant.builtin.boolean
(null) @constant.builtin
[
  ";"
  ","
] @punctuation.delimiter
[
  "->"
  ":="
] @operator
