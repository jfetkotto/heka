; From Mitos, under the Mozilla Public License 2.0, without comments.
(section_name
  (text) @type)
(comment) @comment
[
  "["
  "]"
] @punctuation.bracket
"=" @operator
(setting
  (setting_name) @variable.other.member
  ((setting_value) @string)?)
