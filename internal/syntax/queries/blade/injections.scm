; From Mitos, under the Mozilla Public License 2.0, without comments.
((comment) @injection.content
  (#set! injection.language "comment"))
((script_element
  (raw_text) @injection.content)
  (#set! injection.language "javascript"))
((style_element
  (raw_text) @injection.content)
  (#set! injection.language "css"))
(attribute
  (attribute_name) @_attr
  (#eq? @_attr "pattern")
  (quoted_attribute_value
    (attribute_value) @injection.content)
  (#set! injection.language "regex"))
(attribute
  (attribute_name) @_attr
  (#eq? @_attr "onclick")
  (quoted_attribute_value
    (attribute_value) @injection.content)
  (#set! injection.language "javascript"))
((comment) @injection.content
  (#set! injection.language "comment"))
((php_only) @injection.content
  (#set! injection.language "php-only"))
((parameter) @injection.content
  (#set! injection.include-children)
  (#set! injection.language "php-only"))
(attribute
  (attribute_name) @_attr
  (#any-of? @_attr
    "wire:click" "wire:submit" "wire:model" "wire:loading" "wire:navigate" "wire:current"
    "wire:cloak" "wire:dirty" "wire:confirm" "wire:transition" "wire:init" "wire:poll"
    "wire:offline" "wire:ignore" "wire:replace" "wire:show" "wire:stream" "wire:text")
  (quoted_attribute_value
    (attribute_value) @injection.content)
  (#set! injection.language "javascript"))
(attribute
  (attribute_name) @_attr
  (#match? @_attr "^x-[a-z]+")
  (quoted_attribute_value
    (attribute_value) @injection.content)
  (#set! injection.language "javascript"))
(attribute
  (attribute_name) @_attr
  (#match? @_attr "^@[a-z]+")
  (quoted_attribute_value
    (attribute_value) @injection.content)
  (#set! injection.language "javascript"))
(element
  (_
    (tag_name) @_tag
    (#match? @_tag "[^x][^-]")
    (attribute
      (attribute_name) @_attr
      (#match? @_attr "^:[a-z]+")
      (quoted_attribute_value
        (attribute_value) @injection.content)
      (#set! injection.combined)
      (#set! injection.language "javascript"))))
(element
  (_
    (tag_name) @_tag
    (#match? @_tag "^x-[a-z]+")
    (attribute
      (attribute_name) @_attr
      (#match? @_attr "^::[a-z]+")
      (quoted_attribute_value
        (attribute_value) @injection.content)
      (#set! injection.language "javascript"))))
(element
  (_
    (attribute_name) @_attr
    (#match? @_attr "^:[a-z]+")
    (quoted_attribute_value
      (attribute_value) @injection.content)
    (#set! injection.language "javascript")))
(element
  (_
    (tag_name) @_tag
    (#match? @_tag "^x-[a-z]+")
    (attribute
      (attribute_name) @_attr
      (#match? @_attr "^:[a-z]+")
      (quoted_attribute_value
        (attribute_value) @injection.content)
      (#set! injection.language "php-only"))))
