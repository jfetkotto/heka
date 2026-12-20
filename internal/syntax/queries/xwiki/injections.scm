; From Mitos, under the Mozilla Public License 2.0, without comments.
(macro
  name: (macro_name) @_macro_name
  params: (macro_params
    (macro_param
      name: (param_name) @_param_name
      value: (param_value
        (string
          (string_content) @injection.language))))
  (macro_content) @injection.content
  (#match? @_macro_name "^code$")
  (#match? @_param_name "^language$"))
(macro
  name: (macro_name) @_macro_name
  (macro_content) @injection.content
  (#match? @_macro_name "^html$")
  (#set! injection.language "html"))
(macro
  name: (macro_name) @_macro_name
  (macro_content) @injection.content
  (#match? @_macro_name "^python$")
  (#set! injection.language "python"))
(macro
  name: (macro_name) @_macro_name
  (macro_content) @injection.content
  (#match? @_macro_name "^ruby$")
  (#set! injection.language "ruby"))
(macro
  name: (macro_name) @_macro_name
  (macro_content) @injection.content
  (#match? @_macro_name "^groovy$")
  (#set! injection.language "^groovy"))
(macro
  name: (macro_name) @_macro_name
  (macro_content) @injection.content
  (#match? @_macro_name "^velocity$")
  (#set! injection.language "^velocity"))
(macro
  name: (macro_name) @_macro_name
  (macro_content) @injection.content
  (#match? @_macro_name "^php$")
  (#set! injection.language "php"))
