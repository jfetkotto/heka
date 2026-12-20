; From Mitos, under the Mozilla Public License 2.0, without comments.
((comment) @injection.content
  (#set! injection.language "comment"))
((line_continuation_comment) @injection.content
  (#set! injection.language "comment"))
((shell_fragment) @injection.content
  (#set! injection.language "bash")
  (#set! injection.include-children))
