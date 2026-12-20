; From Mitos, under the Mozilla Public License 2.0, without comments.
(call_expression
  function: [
    (identifier) @injection.language
    (member_expression
      property: (property_identifier) @injection.language)
  ]
  arguments: (template_string) @injection.content)
((glimmer_template) @injection.content
  (#set! injection.language "glimmer")
  (#set! injection.include-children))
((call_expression
  function: ((identifier) @_name
    (#eq? @_name "hbs"))
  arguments: (template_string) @injection.content)
  (#set! injection.language "glimmer"))
(call_expression
  function: [
    (identifier) @injection.language
    (member_expression
      property: (property_identifier) @injection.language)
  ]
  arguments: (template_string
    (string_fragment) @injection.content)
  (#any-of? @injection.language "html" "css" "json" "sql" "js" "ts" "bash"))
(call_expression
  function: [
    (identifier) @_template_function_name
    (member_expression
      property: (property_identifier) @_template_function_name)
  ]
  arguments: (template_string
    (string_fragment) @injection.content)
  (#eq? @_template_function_name "$")
  (#set! injection.language "bash"))
((call_expression
  function: (identifier) @_template_function_name
  arguments: [
    (template_string
      (string_fragment) @injection.content)
    (arguments
      .
      [
        (string
          (string_fragment) @injection.content)
        (template_string
          (string_fragment) @injection.content)
      ])
  ])
  (#any-of? @_template_function_name "gql" "graphql")
  (#set! injection.language "graphql"))
([
  (string
    (string_fragment) @injection.content)
  (template_string
    (string_fragment) @injection.content)
]
  (#match? @injection.content "^\\s*#graphql")
  (#set! injection.language "graphql"))
((comment) @_ecma_comment
  .
  [
    (string
      (string_fragment) @injection.content)
    (template_string
      (string_fragment) @injection.content)
    (call_expression
      arguments: (template_string
        (string_fragment) @injection.content))
  ]
  (#eq? @_ecma_comment "/* GraphQL */")
  (#set! injection.language "graphql"))
((regex_pattern) @injection.content
  (#set! injection.language "regex"))
((comment) @injection.content
  (#set! injection.language "jsdoc")
  (#match? @injection.content "^/\\*+"))
((comment) @injection.content
  (#set! injection.language "comment")
  (#match? @injection.content "^//"))
(call_expression
  function: (member_expression
    object: (identifier) @_object
    property: (property_identifier) @_property
    (#any-of? @_property "querySelector" "querySelectorAll" "closest" "matches"))
  arguments: (arguments
    (string
      (string_fragment) @injection.content))
  (#set! injection.language "css"))
(call_expression
  function: (identifier) @_name
  (#any-of? @_name "createGlobalStyle" "keyframes" "injectGlobal")
  arguments: (template_string
    (string_fragment) @injection.content)
  (#set! injection.language "css"))
(call_expression
  function: (member_expression
    object: (identifier) @_styled
    (#eq? @_styled "styled"))
  arguments: (template_string
    (string_fragment) @injection.content)
  (#set! injection.language "css"))
(call_expression
  function: (call_expression
    function: (identifier) @_styled
    (#eq? @_styled "styled"))
  arguments: (template_string
    (string_fragment) @injection.content)
  (#set! injection.language "css"))
