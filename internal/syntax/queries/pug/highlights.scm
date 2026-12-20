; From Mitos, under the Mozilla Public License 2.0, without comments.
(comment) @comment
(doctype
  "doctype" @keyword.storage.type
  (doctype_name) @type.enum.variant)
(tag_name) @constant
(id) @attribute
(class) @attribute
(attribute_name) @attribute
(quoted_attribute_value) @string
(conditional
  (keyword) @keyword.control.conditional)
(case
  (keyword) @keyword.control
  (when
    (keyword) @keyword.control))
(each
  (keyword) @keyword.control.repeat)
(else
  (keyword) @keyword.control.conditional)
(while
  (keyword) @keyword.control.repeat)
(mixin_definition
  (keyword) @keyword.function
  (mixin_name) @function.method)
(mixin_use
  "+" @operator
  (mixin_name) @function.method)
(include
  (keyword) @keyword.directive
  (filename) @string.special.path)
(extends
  (keyword) @keyword.directive
  (filename) @string.special.path)
(block_definition
  (keyword) @keyword.directive
  (block_name) @function.method)
(block_append
  (keyword) @keyword.directive
  (block_name) @function.method)
(block_prepend
  (keyword) @keyword.directive
  (block_name) @function.method)
(filter
  ":" @function.macro
  (filter_name) @function.macro
  (content) @special)
(unbuffered_code
  "-" @special)
