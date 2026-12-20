; From Mitos, under the Mozilla Public License 2.0, without comments.
(line_comment) @comment.line
(doc_comment) @comment.block.documentation
(identifier) @variable
(argument_patterns
  (identifier_pattern
    (identifier) @variable.parameter))
(argument_patterns
  (_
    (identifier_pattern
      (identifier) @variable.parameter)))
(argument_patterns
  (_
    (_
      (identifier_pattern
        (identifier) @variable.parameter))))
(argument_patterns
  (_
    (_
      (_
        (identifier_pattern
          (identifier) @variable.parameter)))))
(argument_patterns
  (_
    (_
      (_
        (_
          (identifier_pattern
            (identifier) @variable.parameter))))))
(argument_patterns
  (_
    (_
      (_
        (_
          (_
            (identifier_pattern
              (identifier) @variable.parameter)))))))
(spread_pattern
  (identifier) @variable.parameter)
(match_branch
  pattern: (_
    (identifier_pattern
      (identifier) @variable.parameter)))
(tag_pattern
  (_)*
  (identifier_pattern
    (identifier) @variable.parameter))
(identifier_pattern
  (identifier) @variable.parameter)
(value_declaration
  (decl_left
    (identifier_pattern
      (identifier) @variable)))
(wildcard_pattern) @variable.builtin
(field_name) @variable.other.member
(field_access_expr
  (identifier) @variable.other.member)
(variable_expr
  (module)
  (identifier) @variable.other.member)
(record_field_pattern
  (_
    (identifier) @variable))
(module) @namespace
(concrete_type) @type
(tag_type) @type.enum.variant
(bound_variable) @type.parameter
(inferred) @comment.unused
((concrete_type) @type.builtin
  (#any-of? @type.builtin
    "Bool" "Box" "Dec" "Decode" "Dict" "Encode" "F32" "F64" "Hash" "Inspect" "Int" "I8" "I16" "I32"
    "I64" "I128" "List" "Num" "Result" "Set" "Str" "U8" "U16" "U32" "U64" "U128"))
(alias_type_def
  (apply_type
    (concrete_type) @type.definition))
(opaque_type_def
  (apply_type
    (concrete_type) @type.definition))
(nominal_type_def
  (apply_type
    (concrete_type) @type.definition))
(string) @string
(multiline_string) @string
(const_pattern
  (string_pattern_capture)) @string
(package_uri) @string.special.url
(escape_char) @constant.character.escape
(char) @constant.character
(interpolation_char
  "${" @punctuation.special)
(interpolation_char
  "}" @punctuation.special)
(string_pattern_capture
  "${" @punctuation.special)
(string_pattern_capture
  "}" @punctuation.special)
(float) @constant.numeric.float
((number_with_suffix) @constant.numeric.float
  (#match? @constant.numeric.float "^[+-]?[0-9][0-9_]*(\\.[0-9]|[eE])"))
(int) @constant.numeric.integer
(xint) @constant.numeric.integer
((number_with_suffix) @constant.numeric.integer
  (#not-match? @constant.numeric.integer "^[+-]?[0-9][0-9_]*(\\.[0-9]|[eE])"))
[
  "for"
  "while"
] @keyword.control.repeat
"import" @keyword.control.import
[
  "if"
  "else"
  (match)
] @keyword.control.conditional
"return" @keyword.control.return
[
  "app"
  (as)
  "as"
  (break_expr)
  "crash"
  "expect"
  "exposing"
  "hosted"
  "in"
  "module"
  "package"
  "packages"
  "platform"
  "provides"
  "requires"
  "targets"
  (to)
  "var"
  (where)
] @keyword.control
"dbg" @function.builtin
(annotation_type_def
  (annotation_pre_colon
    (identifier) @variable))
(annotation_type_def
  (annotation_pre_colon
    (identifier) @function.declaration)
  (function_type))
(annotation_type_def
  (annotation_pre_colon
    (identifier) @function.declaration)
  (where_implements
    type: (function_type)))
(value_declaration
  (decl_left
    (identifier_pattern
      (identifier) @function))
  (expr_body
    (anon_fun_expr)))
(value_declaration
  (decl_left
    (identifier_pattern
      (identifier) @function))
  (expr_body
    (function_call_pnc_expr
      caller: (anon_fun_expr))))
(value_declaration
  (decl_left
    (identifier_pattern
      (identifier) @function))
  (expr_body
    (bin_op_expr
      part: (function_call_pnc_expr
        caller: (anon_fun_expr)))))
(function_call_pnc_expr
  caller: (variable_expr
    (identifier) @function.call))
(function_call_pnc_expr
  caller: (field_access_expr
    (identifier) @function.method.call))
(function_call_pnc_expr
  caller: (variable_expr
    (module)
    (identifier) @function.method.call))
(bin_op_expr
  (operator
    "->")
  .
  (variable_expr
    (identifier) @function.call))
((inferred_associated_annotation
  (annotation_pre_colon
    (identifier) @function))
  (#match? @function "^(is_eq|to_hash|parser_for|encoder_for|map|map!)$"))
(static_dispatch_target
  (identifier) @function.method)
(tag
  (identifier) @constructor)
(tag_expr
  (tag
    (identifier) @constructor))
(nominal_constructor_expr
  (tag
    (identifier) @constructor.call))
(function_call_pnc_expr
  caller: (tag_expr
    (tag
      (identifier) @constructor.call)))
(tag_expr
  (tag
    (module) @namespace
    "."
    (identifier) @constant.builtin.boolean)
  (#eq? @namespace "Bool")
  (#any-of? @constant.builtin.boolean "True" "False"))
(import_expr
  (exposing
    (ident
      (identifier) @special)))
(module_header
  (module_exposes
    (ident
      (identifier) @special)))
(module_header
  (module_exposes
    (ident
      (module) @special)))
(app_header
  (packages_list
    (platform_ref) @special))
(app_header
  (provides_list
    (identifier) @special))
(import_expr
  (import_path
    (identifier) @namespace))
(import_expr
  (import_ident
    [
      (identifier)
      (module)
    ] @namespace))
[
  ","
  ":"
  (arrow)
] @punctuation.delimiter
[
  "("
  ")"
  "{"
  "}"
  "["
  "]"
  "|"
  ".{"
  ".("
] @punctuation.bracket
(nominal_methods
  ".{" @punctuation.bracket)
(nominal_methods
  "}" @punctuation.bracket)
[
  "="
  "."
  "&"
  "->"
  ".."
  "!"
  "*"
  "-"
  "^"
  (fat_arrow)
  (operator)
  (operator_identifier)
  (suffix_operator)
] @operator
(default_value) @operator
