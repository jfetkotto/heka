; From Mitos, under the Mozilla Public License 2.0, without comments.
(label_codeblock
  (codeblock_language) @injection.language
  (codeblock_content) @injection.content)
((label_codeblock
  (codeblock_content) @injection.content) @_codeblock
  (#match? @_codeblock "^[^a-zA-Z0-9_\\s]+\\s")
  (#set! injection.language "markdown"))
