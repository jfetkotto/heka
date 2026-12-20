; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 1 patterns, for nodes that the grammar heka uses does not have.
(element
  (start_tag)
  (_)* @xml-element.inside
  (end_tag))
(element) @xml-element.around
(comment) @comment.around
(snippet_name) @function.inside
