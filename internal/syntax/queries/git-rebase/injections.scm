; From Mitos, under the Mozilla Public License 2.0.
(((command) @attribute
  (message)? @injection.content)
  (#match? @attribute "^(x|exec)$")
  (#set! injection.language "bash"))
