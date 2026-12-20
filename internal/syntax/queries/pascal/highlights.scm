; From Mitos, under the Mozilla Public License 2.0, without comments.
(exprBinary
  ((identifier) @constant
    (#match? @constant "^[A-Z][A-Z0-9_]+$|^[a-z]{2,3}[A-Z].+$")))
(exprUnary
  ((identifier) @constant
    (#match? @constant "^[A-Z][A-Z0-9_]+$|^[a-z]{2,3}[A-Z].+$")))
(assignment
  rhs: ((identifier) @constant
    (#match? @constant "^[A-Z][A-Z0-9_]+$|^[a-z]{2,3}[A-Z].+$")))
(exprBrackets
  ((identifier) @constant
    (#match? @constant "^[A-Z][A-Z0-9_]+$|^[a-z]{2,3}[A-Z].+$")))
(exprParens
  ((identifier) @constant
    (#match? @constant "^[A-Z][A-Z0-9_]+$|^[a-z]{2,3}[A-Z].+$")))
(exprDot
  rhs: ((identifier) @constant
    (#match? @constant "^[A-Z][A-Z0-9_]+$|^[a-z]{2,3}[A-Z].+$")))
(exprTpl
  args: ((identifier) @constant
    (#match? @constant "^[A-Z][A-Z0-9_]+$|^[a-z]{2,3}[A-Z].+$")))
(exprArgs
  ((identifier) @constant
    (#match? @constant "^[A-Z][A-Z0-9_]+$|^[a-z]{2,3}[A-Z].+$")))
(declEnumValue
  ((identifier) @constant
    (#match? @constant "^[A-Z][A-Z0-9_]+$|^[a-z]{2,3}[A-Z].+$")))
(defaultValue
  ((identifier) @constant
    (#match? @constant "^[A-Z][A-Z0-9_]+$|^[a-z]{2,3}[A-Z].+$")))
(statement
  ((identifier) @keyword.control.return
    (#match? @keyword.control.return "^[eE][xX][iI][tT]$")))
(statement
  (exprCall
    entity: ((identifier) @keyword.control.return
      (#match? @keyword.control.return "^[eE][xX][iI][tT]$"))))
(statement
  ((identifier) @keyword.control.repeat
    (#match? @keyword.control.repeat "^[bB][rR][eE][aA][kK]$")))
(statement
  ((identifier) @keyword.control.repeat
    (#match? @keyword.control.repeat "^[cC][oO][nN][tT][iI][nN][uU][eE]$")))
(statement
  (exprDot
    rhs: (exprTpl
      entity: (identifier) @function)))
(statement
  (exprTpl
    entity: (identifier) @function))
(statement
  (exprDot
    rhs: (identifier) @function))
(statement
  (identifier) @function)
(inherited) @function
(exprCall
  entity: (exprDot
    rhs: (exprTpl
      entity: (identifier) @function)))
(exprCall
  entity: (exprDot
    rhs: (identifier) @function))
(exprCall
  entity: (exprTpl
    entity: (identifier) @function))
(exprCall
  entity: (identifier) @function)
(declSection
  (declVars
    (declVar
      name: (identifier) @variable.other.member)))
(declSection
  (declField
    name: (identifier) @variable.other.member))
(declClass
  (declField
    name: (identifier) @variable.other.member))
(exprDot
  rhs: (exprDot) @variable.other.member)
(exprDot
  rhs: (identifier) @variable.other.member)
(recInitializerField
  name: (identifier) @variable.other.member)
(declVar
  name: (identifier) @variable)
(declConst
  name: (identifier) @constant)
(declEnumValue
  name: (identifier) @constant)
(varDef
  (identifier) @variable)
(varAssignDef
  (identifier) @variable)
[
  (caseLabel)
  (label)
] @constant
(procAttribute
  (identifier) @constant)
(procExternal
  (identifier) @constant)
(typeref) @type
(exceptionHandler
  variable: (identifier) @variable.parameter)
(genericArg
  type: (typeref) @type)
(genericArg
  name: (identifier) @variable.parameter)
(declProc
  name: (genericDot
    lhs: (identifier) @type))
(declType
  (genericDot
    (identifier) @type))
(genericDot
  (genericTpl
    (identifier) @type))
(genericDot
  (genericDot
    (identifier) @type))
(genericTpl
  entity: (genericDot
    (identifier) @type))
(genericTpl
  entity: (identifier) @type)
(declArg
  name: (identifier) @variable.parameter)
(declProp
  name: (identifier) @function)
(declProp
  getter: (identifier) @variable.other.member)
(declProp
  setter: (identifier) @variable.other.member)
(declProc
  name: (genericDot
    rhs: (genericTpl
      entity: (identifier) @function)))
(declProc
  name: (genericDot
    rhs: (identifier) @function))
(declProc
  name: (genericTpl
    entity: (identifier) @function))
(declProc
  name: (identifier) @function)
(declType
  name: (genericTpl
    entity: (identifier) @type))
(declType
  name: (identifier) @type)
(comment) @comment
(pp) @function.macro
(exprBinary
  (identifier) @variable)
(exprUnary
  (identifier) @variable)
(assignment
  (identifier) @variable)
(exprBrackets
  (identifier) @variable)
(exprParens
  (identifier) @variable)
(exprDot
  (identifier) @variable)
(exprTpl
  (identifier) @variable)
(exprArgs
  (identifier) @variable)
(defaultValue
  (identifier) @variable)
(literalNumber) @constant.numeric
(literalString) @string
[
  (kTrue)
  (kFalse)
] @constant.builtin.boolean
(kNil) @constant.builtin
[
  (kOr)
  (kXor)
  (kDiv)
  (kMod)
  (kAnd)
  (kShl)
  (kShr)
  (kNot)
  (kIs)
  (kAs)
  (kIn)
] @keyword.operator
[
  (kDot)
  (kAdd)
  (kSub)
  (kMul)
  (kFdiv)
  (kAssign)
  (kAssignAdd)
  (kAssignSub)
  (kAssignMul)
  (kAssignDiv)
  (kEq)
  (kLt)
  (kLte)
  (kGt)
  (kGte)
  (kNeq)
  (kAt)
  (kHat)
] @operator
".." @punctuation.special
[
  ";"
  ","
  ":"
  (kEndDot)
] @punctuation.delimiter
[
  "("
  ")"
  "["
  "]"
] @punctuation.bracket
(procAttribute
  (kPublic) @attribute)
[
  (kDefault)
  (kIndex)
  (kNodefault)
  (kStored)
  (kDispId)
  (kStatic)
  (kVirtual)
  (kAbstract)
  (kSealed)
  (kDynamic)
  (kOverride)
  (kOverload)
  (kReintroduce)
  (kInline)
  (kForward)
  (kStdcall)
  (kCdecl)
  (kCppdecl)
  (kPascal)
  (kRegister)
  (kMwpascal)
  (kExternal)
  (kName)
  (kMessage)
  (kDeprecated)
  (kExperimental)
  (kPlatform)
  (kUnimplemented)
  (kCvar)
  (kExport)
  (kFar)
  (kNear)
  (kSafecall)
  (kAssembler)
  (kNostackframe)
  (kInterrupt)
  (kNoreturn)
  (kIocheck)
  (kLocal)
  (kHardfloat)
  (kSoftfloat)
  (kMs_abi_default)
  (kMs_abi_cdecl)
  (kSaveregisters)
  (kSysv_abi_default)
  (kSysv_abi_cdecl)
  (kVectorcall)
  (kVarargs)
  (kWinapi)
  (kAlias)
  (kDelayed)
  (rttiAttributes)
  (procAttribute)
] @attribute
[
  (kProgram)
  (kLibrary)
  (kUnit)
  (kUses)
  (kBegin)
  (kEnd)
  (kAsm)
  (kVar)
  (kThreadvar)
  (kConst)
  (kResourcestring)
  (kConstref)
  (kOut)
  (kType)
  (kLabel)
  (kExports)
  (kAbsolute)
  (kProperty)
  (kRead)
  (kWrite)
  (kImplements)
  (kClass)
  (kInterface)
  (kDispInterface)
  (kObject)
  (kRecord)
  (kObjcclass)
  (kObjccategory)
  (kObjcprotocol)
  (kArray)
  (kFile)
  (kString)
  (kSet)
  (kOf)
  (kHelper)
  (kPacked)
  (kInherited)
  (kGeneric)
  (kSpecialize)
  (kFunction)
  (kProcedure)
  (kConstructor)
  (kDestructor)
  (kOperator)
  (kReference)
  (kInterface)
  (kImplementation)
  (kInitialization)
  (kFinalization)
  (kPublished)
  (kPublic)
  (kProtected)
  (kPrivate)
  (kStrict)
  (kRequired)
  (kOptional)
  (kTry)
  (kExcept)
  (kFinally)
  (kRaise)
  (kOn)
  (kCase)
  (kWith)
  (kGoto)
] @keyword
[
  (kFor)
  (kTo)
  (kDownto)
  (kDo)
  (kWhile)
  (kRepeat)
  (kUntil)
] @keyword.control.repeat
[
  (kIf)
  (kThen)
  (kElse)
] @keyword.control.conditional
