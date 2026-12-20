; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  "abstract"
  "all"
  "at"
  "case"
  "end"
  "extends"
  "external"
  "external_as_list"
  "for"
  "is"
  "limited"
  "null"
  "others"
  "package"
  "renames"
  "type"
  "use"
  "when"
  "with"
] @keyword
(project_declaration
  "project" @keyword)
(project_qualifier
  _ @keyword)
[
  ":="
  "&"
  "|"
  "=>"
] @operator
(comment) @comment
(string_literal) @string
(numeric_literal) @constant.numeric
(typed_string_declaration
  name: (identifier) @type)
(variable_declaration
  type: (name
    (identifier) @type .))
(variable_declaration
  name: (identifier) @variable)
(variable_reference
  (name
    (identifier) @variable .) .)
(builtin_function_call
  name: _ @function.builtin)
(attribute_declaration
  name: (identifier) @attribute)
(attribute_reference
  (identifier) @attribute)
(variable_reference
  (name
    (identifier) @function .)
  "'")
(package_declaration
  [
    name: (identifier) @function
    endname: (identifier) @function
    origname: (name
      (identifier) @function .)
    basename: (name
      (identifier) @function .)
  ])
