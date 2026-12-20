; From Mitos, under the Mozilla Public License 2.0, without comments.
((comment) @injection.content
  (#set! injection.language "comment"))
(call_stmt
  invoked: (var
    table_name: (name)
    (key
      field_name: (name) @_method))
  (arglist
    .
    (_)
    .
    (string) @injection.content)
  (#any-of? @_method "find" "format" "match" "gmatch" "gsub")
  (#set! injection.language "luap"))
(call_stmt
  method_table: (_)
  method_name: (name) @_method
  (arglist
    .
    (string) @injection.content)
  (#any-of? @_method "find" "format" "match" "gmatch" "gsub")
  (#set! injection.language "luap"))
((call_stmt
  invoked: (var
    table_name: (name) @_table
    (key
      field_name: (name) @_function))
  (arglist
    .
    (string) @injection.content))
  (#eq? @_table "string")
  (#eq? @_function "format")
  (#set! injection.language "lua-format-string"))
((call_stmt
  method_table: (exp_wrap
    (string) @injection.content)
  method_name: (name) @_function)
  (#eq? @_function "format")
  (#set! injection.language "lua-format-string"))
