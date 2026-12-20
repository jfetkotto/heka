; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 19 patterns, for nodes that the grammar heka uses does not have.
[
  ","
  ";"
  "."
  ":"
  "*"
  "**"
] @punctuation.delimiter
[
  "alias"
  "alignof"
  "annotation"
  "asm"
  "begin"
  "case"
  "def"
  "do"
  "end"
  "extend"
  "forall"
  "fun"
  "in"
  "include"
  "instance_alignof"
  "instance_sizeof"
  "macro"
  "of"
  "offsetof"
  "out"
  "pointerof"
  "select"
  "sizeof"
  "then"
  "type"
  "typeof"
  "uninitialized"
  "verbatim"
  "when"
  "with"
] @keyword
[
  "else"
  "elsif"
  "if"
  "unless"
] @keyword.control.conditional
[
  "for"
  "until"
  "while"
] @keyword.control.repeat
"require" @keyword.control.import
[
  "break"
  "next"
  "return"
  "yield"
] @keyword.control.return
[
  "ensure"
  "rescue"
] @keyword.control.exception
[
  "class"
  "enum"
  "lib"
  "module"
  "struct"
  "union"
] @keyword.storage.type
(conditional
  [
    "?"
    ":"
  ] @keyword.control.conditional)
["abstract"] @keyword
(pseudo_constant) @constant.builtin
(char
  ["'"] @string)
(string
  ["\""] @string)
(symbol
  [":" ":\"" "\""] @string.special.symbol)
(command
  ["`"] @string.special)
(regex
  "/" @punctuation.bracket)
(regex_modifier) @string.special.symbol
[
  (heredoc_start)
  (heredoc_end)
] @string.special.symbol
(integer) @constant.numeric.integer
(float) @constant.numeric.float
[
  (true)
  (false)
] @constant.builtin.boolean
(nil) @constant.builtin
(self) @variable.builtin
(comment) @comment
((comment)+ @comment.block.documentation
  .
  [(class_def) (struct_def) (method_def) (abstract_method_def) (module_def) (enum_def) (annotation_def) (alias) (const_assign)])
[
  "="
  "=>"
  "->"
  "&"
  (operator)
] @operator
[
  "("
  ")"
  "["
  "@["
  "]"
  "{"
  "}"
] @punctuation.bracket
(index_call
  method: (operator) @punctuation.bracket
  [
    "]"
    "]?"
  ] @punctuation.bracket)
(block
  "|" @punctuation.bracket)
[
  "{%"
  "%}"
  "{{"
  "}}"
] @keyword.directive
(interpolation
  "#{" @punctuation.special
  "}" @punctuation.special)
(nilable_type
  "?" @type)
(union_type
  "|" @operator)
(annotation
  (constant) @attribute)
(identifier) @variable
(param
  name: (identifier) @variable.parameter)
(method_def
  name: (identifier) @function.method.definition)
(abstract_method_def
  name: (identifier) @function.method)
[
  (class_var)
  (instance_var)
] @variable.other.member
(named_expr
  name: (identifier) @variable.other.member
  ":" @variable.other.member)
(named_type
  name: (identifier) @variable.other.member)
(call
  method: (_) @keyword
  arguments: (argument_list
    [
      (type_declaration
        var: (_) @function.method.call)
      (assign
        lhs: (_) @function.method.call)
      (_) @function.method.call
    ])
  (#match? @keyword "^(class_)?(getter|setter|property)[?!]?$"))
(call
  method: (_) @keyword
  (#match? @keyword "^(record|is_a\\?|as|as\\?|responds_to\\?|nil\\?|\\!)$"))
(call
  method: (_) @function.method.call)
(implicit_object_call
  method: (_) @function.method)
(assign_call
  method: (_) @function.method)
((identifier) @variable.builtin
  (#match? @variable.builtin "^(previous_def|super)$"))
[
  (constant)
  (generic_instance_type)
  (generic_type)
] @type
(constant
  "::" @punctuation.delimiter)
[ (char) (string) (heredoc_content) ] @string
(symbol) @string.special.symbol
(command) @string.special
(regex) @string.regexp
[ (char_escape_sequence) (string_escape_sequence) (regex_escape_sequence) ] @constant.character.escape
[ "private" "protected" ] @keyword
