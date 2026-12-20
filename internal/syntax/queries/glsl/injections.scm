; From Mitos, under the Mozilla Public License 2.0, without comments.
((comment) @injection.content
  (#set! injection.language "comment"))
((preproc_arg) @injection.content
  (#set! injection.language "c")
  (#set! injection.include-children))
((preproc_arg) @injection.content
  (#set! injection.language "glsl"))
