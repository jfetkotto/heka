; From the grammar svelte, under its licence, with the names of scopes changed.
(tag_name) @tag
(erroneous_end_tag_name) @tag.error
(doctype) @constant
(attribute_name) @attribute
(attribute_value) @string
(comment) @comment
(raw_text) @_none
[
  "<"
  ">"
  "</"
  "/>"
] @punctuation.bracket
"=" @operator
((element
  (start_tag
    (tag_name) @_tag)
  (text) @markup.heading)
  (#eq? @_tag "title"))
((element
  (start_tag
    (tag_name) @_tag)
  (text) @markup.heading.1)
  (#eq? @_tag "h1"))
((element
  (start_tag
    (tag_name) @_tag)
  (text) @markup.heading.2)
  (#eq? @_tag "h2"))
((element
  (start_tag
    (tag_name) @_tag)
  (text) @markup.heading.3)
  (#eq? @_tag "h3"))
((element
  (start_tag
    (tag_name) @_tag)
  (text) @markup.heading.4)
  (#eq? @_tag "h4"))
((element
  (start_tag
    (tag_name) @_tag)
  (text) @markup.heading.5)
  (#eq? @_tag "h5"))
((element
  (start_tag
    (tag_name) @_tag)
  (text) @markup.heading.6)
  (#eq? @_tag "h6"))
((element
  (start_tag
    (tag_name) @_tag)
  (text) @markup.bold)
  (#any-of? @_tag "strong" "b"))
((element
  (start_tag
    (tag_name) @_tag)
  (text) @markup.italic)
  (#any-of? @_tag "em" "i"))
((element
  (start_tag
    (tag_name) @_tag)
  (text) @markup.strikethrough)
  (#any-of? @_tag "s" "del"))
((element
  (start_tag
    (tag_name) @_tag)
  (text) @markup.underline)
  (#eq? @_tag "u"))
((element
  (start_tag
    (tag_name) @_tag)
  (text) @markup.raw)
  (#any-of? @_tag "code" "kbd"))
((element
  (start_tag
    (tag_name) @_tag)
  (text) @markup.link.label)
  (#eq? @_tag "a"))
((attribute
  (attribute_name) @_attr
  (quoted_attribute_value
    (attribute_value) @markup.link.url))
  (#any-of? @_attr "href" "src"))
[
  "as"
  "key"
  "html"
  "snippet"
  "render"
] @keyword
"const" @keyword.storage.modifier
[
  "if"
  "else"
  "then"
] @keyword.control.conditional
"each" @keyword.control.repeat
[
  "await"
  "then"
] @keyword.control
"catch" @keyword.control.exception
"debug" @keyword.debug
[
  "{"
  "}"
] @punctuation.bracket
[
  "#"
  ":"
  "/"
  "@"
] @punctuation.bracket
