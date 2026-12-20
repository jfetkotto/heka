; From Mitos, under the Mozilla Public License 2.0, without comments.
((comment) @injection.content
  (#set! injection.language "comment"))
(call
  function: (identifier) @_function
  (#any-of? @_function "local" "run")
  arguments: (argument_list
    .
    (string
      (string_content) @injection.content))
  (#set! injection.language "bash"))
(call
  function: (identifier) @_function
  (#any-of? @_function "custom_build" "local_resource")
  arguments: (argument_list
    .
    (string)
    (string
      (string_content) @injection.content))
  (#set! injection.language "bash"))
(call
  arguments: (argument_list
    (keyword_argument
      name: (identifier) @_keyword_arg
      (#any-of? @_keyword_arg
        "cmd" "serve_cmd" "apply_cmd" "delete_cmd" "cmd_bat" "apply_cmd_bat" "serve_cmd_bat"
        "delete_cmd_bat" "command" "command_bat" "entrypoint")
      value: (string
        (string_content) @injection.content)))
  (#set! injection.language "bash"))
