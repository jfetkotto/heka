; From Mitos, under the Mozilla Public License 2.0.
[
  "require"
  "ignore"
  "replace"
  "go"
  "toolchain"
  "tool"
  "exclude"
  "retract"
  "module"
] @keyword

"=>" @operator

(comment) @comment

[
  (version)
  (go_version)
] @string
