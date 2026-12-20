; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable
((identifier) @constant
  (#match? @constant "^[A-Z][A-Z\\d_]*$"))
[
  "sizeof"
  "offsetof"
  "alignof"
  "_Alignof"
  "asm"
  "__asm__"
] @keyword
[
  "enum"
  "struct"
  "typedef"
  "union"
] @keyword.storage.type
[
  (type_qualifier)
  (storage_class_specifier)
] @keyword.storage.modifier
[
  "goto"
  "break"
  "continue"
] @keyword.control
[
  "do"
  "for"
  "while"
] @keyword.control.repeat
[
  "if"
  "else"
  "switch"
  "case"
  "default"
] @keyword.control.conditional
"return" @keyword.control.return
[
  "defined"
  "#define"
  "#elif"
  "#else"
  "#endif"
  "#if"
  "#ifdef"
  "#ifndef"
  "#elifdef"
  "#elifndef"
  "#include"
  (preproc_directive)
] @keyword.directive
"..." @punctuation
[
  ","
  "."
  ":"
  "::"
  ";"
  "->"
] @punctuation.delimiter
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
  "[["
  "]]"
] @punctuation.bracket
[
  "+"
  "-"
  "*"
  "/"
  "++"
  "--"
  "%"
  "=="
  "!="
  ">"
  "<"
  ">="
  "<="
  "&&"
  "||"
  "!"
  "&"
  "|"
  "^"
  "~"
  "<<"
  ">>"
  "="
  "+="
  "-="
  "*="
  "/="
  "%="
  "<<="
  ">>="
  "&="
  "^="
  "|="
  "?"
] @operator
(conditional_expression
  ":" @operator)
(pointer_declarator
  "*" @type.builtin)
(abstract_pointer_declarator
  "*" @type.builtin)
[
  (true)
  (false)
] @constant.builtin.boolean
(enumerator
  name: (identifier) @constant)
(string_literal) @string
(system_lib_string) @string
(null) @constant.builtin
(number_literal) @constant.numeric
(char_literal) @constant.character
(escape_sequence) @constant.character.escape
(field_identifier) @variable.other.member
(statement_identifier) @label
(type_identifier) @type
(primitive_type) @type.builtin
(sized_type_specifier) @type.builtin
(type_definition
  declarator: (type_identifier) @type.definition)
(call_expression
  function: (identifier) @function.call)
(call_expression
  function: (field_expression
    field: (field_identifier) @function.call))
(call_expression
  (argument_list
    (identifier) @variable))
(function_declarator
  declarator: [
    (identifier)
    (field_identifier)
  ] @function.declaration)
((call_expression
  function: (identifier) @function.builtin.call)
  (#match? @function.builtin.call "^__builtin_"))
(parameter_declaration
  declarator: (identifier) @variable.parameter)
(parameter_declaration
  (_
    (identifier) @variable.parameter))
(parameter_declaration
  (_
    (_
      (identifier) @variable.parameter)))
(parameter_declaration
  (_
    (_
      (_
        (identifier) @variable.parameter))))
(parameter_declaration
  (_
    (_
      (_
        (_
          (identifier) @variable.parameter)))))
(parameter_declaration
  (_
    (_
      (_
        (_
          (_
            (identifier) @variable.parameter))))))
(preproc_function_def
  name: (identifier) @function.macro.definition)
(attribute
  name: (identifier) @attribute)
[
  "__attribute__"
  "__declspec"
  "__based"
  "__cdecl"
  "__clrcall"
  "__stdcall"
  "__fastcall"
  "__thiscall"
  "__vectorcall"
] @attribute
((identifier) @constant.builtin
  (#any-of? @constant.builtin
    "stderr" "stdin" "stdout" "__FILE__" "__LINE__" "__DATE__" "__TIME__" "__func__" "__FUNCTION__"
    "__PRETTY_FUNCTION__" "__BASE_FILE__" "__STDC__" "__STDC_VERSION__" "__STDC_HOSTED__"
    "__VA_ARGS__" "__VA_OPT__" "__cplusplus"))
(comment) @comment
(function_definition
  declarator: (function_declarator
    declarator: [
      (identifier)
      (field_identifier)
    ] @function.definition))
(function_definition
  declarator: (_
    declarator: (function_declarator
      declarator: [
        (identifier)
        (field_identifier)
      ] @function.definition)))
(function_definition
  declarator: (_
    declarator: (_
      declarator: (function_declarator
        declarator: [
          (identifier)
          (field_identifier)
        ] @function.definition))))
(function_definition
  declarator: (_
    declarator: (_
      declarator: (_
        declarator: (function_declarator
          declarator: [
            (identifier)
            (field_identifier)
          ] @function.definition)))))
(function_definition
  declarator: (_
    declarator: (_
      declarator: (_
        declarator: (_
          declarator: (function_declarator
            declarator: [
              (identifier)
              (field_identifier)
            ] @function.definition))))))
(function_definition
  declarator: (_
    declarator: (_
      declarator: (_
        declarator: (_
          declarator: (_
            declarator: (function_declarator
              declarator: [
                (identifier)
                (field_identifier)
              ] @function.definition)))))))
((identifier) @variable.other.member
  (#match? @variable.other.member "^m_.*$"))
(parameter_declaration
  declarator: (reference_declarator
    (identifier) @variable.parameter))
(variadic_parameter_declaration
  declarator: (variadic_declarator
    (_) @variable.parameter))
(optional_parameter_declaration
  declarator: (_) @variable.parameter)
(field_declaration
  (field_identifier) @variable.other.member)
(field_initializer
  (field_identifier) @variable.other.member)
(function_declarator
  declarator: (field_identifier) @function.method.declaration)
(concept_definition
  name: (identifier) @type)
(alias_declaration
  name: (type_identifier) @type)
(namespace_identifier) @namespace
((namespace_identifier) @type
  (#match? @type "^[A-Z]"))
(case_statement
  value: (qualified_identifier
    (identifier) @constant))
(using_declaration
  .
  "using"
  .
  "namespace"
  .
  [
    (qualified_identifier)
    (identifier)
  ] @namespace)
(destructor_name
  (identifier) @function.method)
(function_declarator
  (qualified_identifier
    (identifier) @function.declaration))
(function_declarator
  (qualified_identifier
    (qualified_identifier
      (identifier) @function.declaration)))
(function_declarator
  (qualified_identifier
    (qualified_identifier
      (qualified_identifier
        (identifier) @function.declaration))))
(function_declarator
  (template_function
    (identifier) @function.call))
(operator_name) @function
"operator" @function
"static_assert" @function.builtin
(call_expression
  (qualified_identifier
    (identifier) @function.call))
(call_expression
  (qualified_identifier
    (qualified_identifier
      (identifier) @function.call)))
(call_expression
  (qualified_identifier
    (qualified_identifier
      (qualified_identifier
        (identifier) @function.call))))
(call_expression
  (template_function
    (identifier) @function.call))
(call_expression
  (qualified_identifier
    (template_function
      (identifier) @function.call)))
(call_expression
  (qualified_identifier
    (qualified_identifier
      (template_function
        (identifier) @function.call))))
(call_expression
  (qualified_identifier
    (qualified_identifier
      (qualified_identifier
        (template_function
          (identifier) @function.call)))))
(function_declarator
  (template_method
    (field_identifier) @function.method.call))
(call_expression
  (field_expression
    (field_identifier) @function.method.call))
((function_declarator
  (qualified_identifier
    (identifier) @constructor.declaration))
  (#match? @constructor.declaration "^[A-Z]"))
((call_expression
  function: (identifier) @constructor.call)
  (#match? @constructor.call "^[A-Z]"))
((call_expression
  function: (qualified_identifier
    name: (identifier) @constructor.call))
  (#match? @constructor.call "^[A-Z]"))
((call_expression
  function: (field_expression
    field: (field_identifier) @constructor.call))
  (#match? @constructor.call "^[A-Z]"))
((field_initializer
  (field_identifier) @constructor
  (argument_list))
  (#match? @constructor "^[A-Z]"))
(this) @variable.builtin
(null
  "nullptr" @constant.builtin)
(true) @constant.builtin.boolean
(false) @constant.builtin.boolean
(raw_string_literal) @string
[
  "try"
  "catch"
  "noexcept"
  "throw"
] @keyword.control.exception
[
  "decltype"
  "explicit"
  "friend"
  "override"
  "using"
  "requires"
  "constexpr"
] @keyword
[
  "class"
  "namespace"
  "template"
  "typename"
  "concept"
] @keyword.storage.type
[
  "co_await"
  "co_yield"
  "co_return"
] @keyword
[
  "public"
  "private"
  "protected"
  "final"
  "virtual"
] @keyword.storage.modifier
[
  "new"
  "delete"
  "xor"
  "bitand"
  "bitor"
  "compl"
  "not"
  "xor_eq"
  "and_eq"
  "or_eq"
  "not_eq"
  "and"
  "or"
] @keyword.operator
"<=>" @operator
"::" @punctuation.delimiter
(template_argument_list
  [
    "<"
    ">"
  ] @punctuation.bracket)
(template_parameter_list
  [
    "<"
    ">"
  ] @punctuation.bracket)
(literal_suffix) @operator
[
  "in"
  "out"
  "inout"
  "uniform"
  "shared"
  "groupshared"
  "discard"
  "cbuffer"
  "row_major"
  "column_major"
  "globallycoherent"
  "centroid"
  "noperspective"
  "nointerpolation"
  "sample"
  "linear"
  "snorm"
  "unorm"
  "point"
  "line"
  "triangleadj"
  "lineadj"
  "triangle"
] @keyword
((identifier) @variable.builtin
  (#match? @variable.builtin "^SV_"))
(hlsl_attribute) @attribute
(hlsl_attribute
  [
    "["
    "]"
  ] @attribute)
"This" @type.builtin
[
  "interface"
  "extension"
  "property"
  "associatedtype"
  "where"
  "var"
  "let"
] @keyword
"__init" @constructor
[
  "__subscript"
  "get"
  "set"
] @function.builtin
((call_expression
  function: (identifier) @function.builtin.call)
  (#any-of? @function.builtin.call
    "frac" "abs" "acos" "acosh" "asin" "asinh" "atan" "atanh" "cos" "cosh" "exp" "exp2" "floor"
    "log" "log10" "log2" "round" "rsqrt" "sin" "sincos" "sinh" "sqrt" "tan" "tanh" "trunc"
    "AllMemoryBarrier" "AllMemoryBarrierWithGroupSync" "DeviceMemoryBarrier"
    "DeviceMemoryBarrierWithGroupSync" "GroupMemoryBarrier" "GroupMemoryBarrierWithGroupSync"
    "abort" "clip" "errorf" "printf" "all" "any" "countbits" "faceforward" "firstbithigh"
    "firstbitlow" "isfinite" "isinf" "isnan" "max" "min" "noise" "pow" "reversebits" "sign"
    "asdouble" "asfloat" "asint" "asuint" "D3DCOLORtoUBYTE4" "f16tof32" "f32tof16" "ceil" "clamp"
    "degrees" "fma" "fmod" "frac" "frexp" "ldexp" "lerp" "mad" "modf" "radiants" "saturate"
    "smoothstep" "step" "cross" "determinant" "distance" "dot" "dst" "length" "lit" "msad4" "mul"
    "normalize" "rcp" "reflect" "refract" "transpose" "ddx" "ddx_coarse" "ddx_fine" "ddy"
    "ddy_coarse" "ddy_fine" "fwidth" "EvaluateAttributeAtCentroid" "EvaluateAttributeAtSample"
    "EvaluateAttributeSnapped" "GetRenderTargetSampleCount" "GetRenderTargetSamplePosition"
    "InterlockedAdd" "InterlockedAnd" "InterlockedCompareExchange" "InterlockedCompareStore"
    "InterlockedExchange" "InterlockedMax" "InterlockedMin" "InterlockedOr" "InterlockedXor"
    "InterlockedCompareStoreFloatBitwise" "InterlockedCompareExchangeFloatBitwise"
    "Process2DQuadTessFactorsAvg" "Process2DQuadTessFactorsMax" "Process2DQuadTessFactorsMin"
    "ProcessIsolineTessFactors" "ProcessQuadTessFactorsAvg" "ProcessQuadTessFactorsMax"
    "ProcessQuadTessFactorsMin" "ProcessTriTessFactorsAvg" "ProcessTriTessFactorsMax"
    "ProcessTriTessFactorsMin" "tex1D" "tex1Dbias" "tex1Dgrad" "tex1Dlod" "tex1Dproj" "tex2D"
    "tex2Dbias" "tex2Dgrad" "tex2Dlod" "tex2Dproj" "tex3D" "tex3Dbias" "tex3Dgrad" "tex3Dlod"
    "tex3Dproj" "texCUBE" "texCUBEbias" "texCUBEgrad" "texCUBElod" "texCUBEproj" "WaveIsFirstLane"
    "WaveGetLaneCount" "WaveGetLaneIndex" "IsHelperLane" "WaveActiveAnyTrue" "WaveActiveAllTrue"
    "WaveActiveBallot" "WaveReadLaneFirst" "WaveReadLaneAt" "WaveActiveAllEqual"
    "WaveActiveAllEqualBool" "WaveActiveCountBits" "WaveActiveSum" "WaveActiveProduct"
    "WaveActiveBitAnd" "WaveActiveBitOr" "WaveActiveBitXor" "WaveActiveMin" "WaveActiveMax"
    "WavePrefixCountBits" "WavePrefixProduct" "WavePrefixSum" "QuadReadAcrossX" "QuadReadAcrossY"
    "QuadReadAcrossDiagonal" "QuadReadLaneAt" "QuadAny" "QuadAll" "WaveMatch" "WaveMultiPrefixSum"
    "WaveMultiPrefixProduct" "WaveMultiPrefixCountBits" "WaveMultiPrefixAnd" "WaveMultiPrefixOr"
    "WaveMultiPrefixXor" "NonUniformResourceIndex" "DispatchMesh" "SetMeshOutputCounts"
    "dot4add_u8packed" "dot4add_i8packed" "dot2add" "RestartStrip" "CalculateLevelOfDetail"
    "CalculateLevelOfDetailUnclamped" "Gather" "GetDimensions" "GetSamplePosition" "Load" "Sample"
    "SampleBias" "SampleCmp" "SampleCmpLevelZero" "SampleGrad" "SampleLevel" "GatherRaw"
    "SampleCmpLevel" "SampleCmpBias" "SampleCmpGrad" "WriteSamplerFeedback"
    "WriteSamplerFeedbackBias" "WriteSamplerFeedbackGrad" "WriteSamplerFeedbackLevel" "Append"
    "Consume" "DecrementCounter" "IncrementCounter" "Load2" "Load3" "Load4" "Store" "Store2"
    "Store3" "Store4" "GatherRed" "GatherGreen" "GatherBlue" "GatherAlpha" "GatherCmp"
    "GatherCmpRed" "GatherCmpGreen" "GatherCmpBlue" "GatherCmpAlpha"))
(interface_requirements
  (identifier) @type)
(binary_expression
  [
    "is"
    "as"
  ]
  right: (identifier) @type)
[
  "as"
  "is"
] @keyword.operator
[
  "__exported"
  "import"
] @keyword.control.import
(property_declaration
  (identifier) @variable.other.member)
(lambda_specifier) @keyword.storage.modifier
(function_definition
  declarator: (function_declarator
    declarator: (qualified_identifier
      name: (identifier) @function.definition)))
(function_definition
  declarator: (function_declarator
    declarator: (qualified_identifier
      name: (qualified_identifier
        name: (identifier) @function.definition))))
(function_definition
  declarator: (function_declarator
    declarator: (qualified_identifier
      name: (qualified_identifier
        name: (qualified_identifier
          name: (identifier) @function.definition)))))
(function_definition
  declarator: (function_declarator
    declarator: (qualified_identifier
      name: (qualified_identifier
        name: (qualified_identifier
          name: (qualified_identifier
            name: (identifier) @function.definition))))))
