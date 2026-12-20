; From Mitos, under the Mozilla Public License 2.0.
; See: https://docs.helix-editor.com/guides/injection.html
((comment) @injection.content
  (#set! injection.language "comment")
  (#match? @injection.content "^//"))
