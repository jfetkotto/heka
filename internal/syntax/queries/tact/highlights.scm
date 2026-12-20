; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  "@name"
  "@interface"
] @attribute
[
  "-"
  "-="
  "+"
  "+="
  "*"
  "*="
  "/"
  "/="
  "%"
  "%="
  "="
  "=="
  "!"
  "!="
  "!!"
  "<"
  "<="
  "<<"
  ">"
  ">="
  ">>"
  "&"
  "|"
  "&&"
  "||"
] @operator
[
  "("
  ")"
  "{"
  "}"
] @punctuation.bracket
[
  ";"
  ","
  "."
  ":"
  "?"
] @punctuation.delimiter
(identifier) @variable
(self) @variable.builtin
(parameter
  name: (identifier) @variable.parameter)
(field
  name: (identifier) @variable.other.member)
(contract_body
  (storage_constant
    name: (identifier) @variable.other.member))
(trait_body
  (storage_constant
    name: (identifier) @variable.other.member))
(field_access_expression
  name: (identifier) @variable.other.member)
(instance_argument
  name: (identifier) @variable.other.member)
(comment) @comment.block
((comment) @comment.line
  (#match? @comment.line "^//"))
(func_identifier) @function
(native_function
  name: (identifier) @function)
(global_function
  name: (identifier) @function)
(static_call_expression
  name: (identifier) @function)
(init_function
  "init" @function.method)
(receive_function
  "receive" @function.method)
(bounced_function
  "bounced" @function.method)
(external_function
  "external" @function.method)
(storage_function
  name: (identifier) @function.method)
(method_call_expression
  name: (identifier) @function.method.call)
((identifier) @function.builtin
  (#any-of? @function.builtin
    "send" "sender" "require" "now" "myBalance" "myAddress" "newAddress" "contractAddress"
    "contractAddressExt" "emit" "cell" "ton" "beginString" "beginComment" "beginTailString"
    "beginStringFromBuilder" "beginCell" "emptyCell" "randomInt" "random" "checkSignature"
    "checkDataSignature" "sha256" "min" "max" "abs" "pow" "throw" "dump" "getConfigParam"
    "nativeThrowWhen" "nativeThrowUnless" "nativeReserve" "nativeRandomize" "nativeRandomizeLt"
    "nativePrepareRandom" "nativeRandom" "nativeRandomInterval")
  (#is-not? local))
[
  "if"
  "else"
] @keyword.control.conditional
[
  "while"
  "repeat"
  "do"
  "until"
] @keyword.control.repeat
"import" @keyword.control.import
"return" @keyword.control.return
"initOf" @keyword.operator
"primitive" @keyword.directive
[
  "fun"
  "native"
] @keyword.function
[
  "contract"
  "trait"
  "struct"
  "message"
  "with"
  "const"
  "let"
] @keyword.storage.type
[
  "get"
  "mutates"
  "extends"
  "virtual"
  "override"
  "inline"
  "abstract"
] @keyword.storage.modifier
[
  "with"
] @keyword
(boolean) @constant.builtin.boolean
((identifier) @constant.builtin
  (#any-of? @constant.builtin
    "SendPayGasSeparately" "SendIgnoreErrors" "SendDestroyIfZero" "SendRemainingValue"
    "SendRemainingBalance")
  (#is-not? local))
(null) @constant.builtin
(integer) @constant.numeric.integer
(storage_constant
  name: (identifier) @constant)
(string) @string
(import
  name: (string) @string.special.path)
(type_identifier) @type
(tlb_serialization
  "as" @keyword
  type: (identifier) @type.builtin
  (#any-of? @type.builtin
    "int8" "int16" "int32" "int64" "int128" "int256" "int257" "uint8" "uint16" "uint32" "uint64"
    "uint128" "uint256" "coins" "remaining" "bytes32" "bytes64"))
((type_identifier) @type.builtin
  (#any-of? @type.builtin "Address" "Bool" "Builder" "Cell" "Int" "Slice" "String" "StringBuilder"))
(map_type
  "map" @type.builtin
  "<" @punctuation.bracket
  ">" @punctuation.bracket)
(bounced_type
  "bounced" @type.builtin
  "<" @punctuation.bracket
  ">" @punctuation.bracket)
((identifier) @type.builtin
  (#eq? @type.builtin "SendParameters")
  (#is-not? local))
(instance_expression
  name: (identifier) @constructor)
(initOf
  name: (identifier) @constructor)
(global_constant
  name: (identifier) @constant)
(storage_variable
  name: (identifier) @variable.other.member)
(asm_function
  name: (identifier) @function)
(escape_sequence) @constant.character.escape
(asm_integer) @constant.numeric.integer
(asm_string) @string
[
  (asm_control_register)
  (asm_stack_register)
] @constant.builtin
[
  (asm_hex_bitstring)
  (asm_bin_bitstring)
  (asm_boc_hex)
] @constant
(tvm_instruction) @function.builtin
(asm_cont_name) @variable
"asm" @keyword.function
[
  "foreach"
  "in"
] @keyword.control.repeat
[
  "try"
  "catch"
] @keyword.control.exception
"codeOf" @keyword.operator
(codeOf
  name: (identifier) @constructor)
(set_type
  "set" @type.builtin
  [
    "<"
    ">"
  ] @punctuation.bracket)
(generic_parameter_list
  [
    "<"
    ">"
  ] @punctuation.bracket)
