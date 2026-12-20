; From Mitos, under the Mozilla Public License 2.0, without comments.
((comment) @injection.content
  (#set! injection.language "comment"))
(cmd
  (command_name) @_command
  (argument_list
    (string) @injection.content)
  (#eq? @_command "findstr")
  (#set! injection.language "regex"))
