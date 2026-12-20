; From Mitos, under the Mozilla Public License 2.0, without comments.
(comment) @comment
(property) @variable
(boolean) @constant.builtin.boolean
[
  (number)
  (adjustment)
] @constant.numeric
[
  "+"
  "="
  (keybind_trigger
    ">")
  (chain_operator)
] @operator
":" @punctuation.delimiter
[
  (string)
  (color)
] @string
(color
  "#" @punctuation.special
  (#eq? @punctuation.special "#"))
(path_value
  "?" @keyword.control.conditional
  (#eq? @keyword.control.conditional "?"))
(palette_index) @variable.other.member
(path_directive
  (property) @keyword.control.import)
(path_directive
  (path_value
    (string) @string.special.path))
(action_name) @function.builtin
(action_argument
  (string) @variable.parameter)
(tuple
  "," @punctuation.delimiter.special
  (#eq? @punctuation.delimiter.special ","))
(keybind_value) @string.special
((keybind_value) @keyword
  (#eq? @keyword "clear"))
[
  (key_qualifier)
  (keybind_modifier)
  (theme_variant)
  (command_modifier)
] @attribute
[
  (modifier_key)
  (key)
] @constant.builtin
(keybind_table) @namespace
