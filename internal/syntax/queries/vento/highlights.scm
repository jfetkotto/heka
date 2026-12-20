; From Mitos, under the Mozilla Public License 2.0, without comments.
(comment) @comment
(front_matter_delimiter) @punctuation.delimiter
"if" @keyword.control.conditional
"/if" @keyword.control.conditional
"else" @keyword.control.conditional
"for" @keyword.control.repeat
"/for" @keyword.control.repeat
"await" @keyword.control
"of" @keyword.control
"layout" @keyword.control
"/layout" @keyword.control
"slot" @keyword
"/slot" @keyword
"default" @keyword
"/default" @keyword
"set" @keyword
"/set" @keyword
"echo" @keyword
"import" @keyword.control.import
"from" @keyword.control.import
"export" @keyword.control.import
"/export" @keyword.control.import
"include" @keyword.control.import
"function" @keyword.function
"/function" @keyword.function
"async" @keyword.function
"fragment" @keyword
"/fragment" @keyword
[
  "{{"
  "{{-"
  "{{>"
  "{{->"
  "{{#"
  "{{#-"
] @punctuation.bracket
[
  "}}"
  "-}}"
  "#}}"
  "-#}}"
] @punctuation.bracket
"|>" @operator
"=" @operator
"," @punctuation.delimiter
(identifier) @variable
(code) @none
(filter
  (code) @function)
