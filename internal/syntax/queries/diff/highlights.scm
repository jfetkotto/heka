; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 4 patterns, for nodes that the grammar heka uses does not have.
[
  (addition)
  (new_file)
] @diff.plus
[
  (deletion)
  (old_file)
] @diff.minus
(commit) @constant
(location) @attribute
(command) @markup.bold
[(comment)] @comment
(score) @constant.numeric
