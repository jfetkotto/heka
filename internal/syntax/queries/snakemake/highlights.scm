; From Mitos, under the Mozilla Public License 2.0, without comments.
[
  ","
  "."
  ":"
  ";"
  (ellipsis)
] @punctuation.delimiter
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
(interpolation
  "{" @punctuation.special
  "}" @punctuation.special)
[
  "-"
  "-="
  "!="
  "*"
  "**"
  "**="
  "*="
  "/"
  "//"
  "//="
  "/="
  "&"
  "&="
  "%"
  "%="
  "^"
  "^="
  "+"
  "->"
  "+="
  "<"
  "<<"
  "<<="
  "<="
  "<>"
  "="
  ":="
  "=="
  ">"
  ">="
  ">>"
  ">>="
  "|"
  "|="
  "~"
  "@="
] @operator
(identifier) @variable
(attribute
  attribute: (identifier) @variable.other.member)
(parameters
  (identifier) @variable.parameter)
(parameters
  (typed_parameter
    (identifier) @variable.parameter))
(parameters
  (default_parameter
    name: (identifier) @variable.parameter))
(parameters
  (typed_default_parameter
    name: (identifier) @variable.parameter))
(parameters
  (list_splat_pattern
    (identifier) @variable.parameter))
(parameters
  (dictionary_splat_pattern
    (identifier) @variable.parameter))
(lambda_parameters
  (identifier) @variable.parameter)
(keyword_argument
  name: (identifier) @variable.parameter)
((identifier) @variable.builtin
  (#any-of? @variable.builtin "self" "cls"))
[
  "async"
  "class"
  "exec"
  "global"
  "nonlocal"
  "print"
  "type"
] @keyword
[
  "and"
  "or"
  "not in"
  "in"
  "not"
  "del"
  "is not"
  "is"
] @keyword.operator
[
  "as"
  "assert"
  "await"
  "from"
  "pass"
  "with"
] @keyword.control
[
  "if"
  "elif"
  "else"
  "match"
  "case"
] @keyword.control.conditional
[
  "raise"
  "try"
  "except"
  "finally"
] @keyword.control.exception
(raise_statement
  "from" @keyword.control.exception)
[
  "def"
  "lambda"
] @keyword.function
"import" @keyword.control.import
[
  "while"
  "for"
  "break"
  "continue"
] @keyword.control.repeat
(for_statement
  "in" @keyword.control.repeat)
(for_in_clause
  "in" @keyword.control.repeat)
[
  "return"
  "yield"
] @keyword.control.return
(yield
  "from" @keyword.control.return)
(dotted_name
  (identifier)* @namespace)
(aliased_import
  alias: (identifier) @namespace)
(none) @constant.builtin
((identifier) @type
  (#match? @type "^[A-Z]"))
(type
  [
    (identifier)
    (none)
  ] @type)
(type
  (_
    [
      (identifier)
      (none)
    ]? @type
    (_
      [
        (identifier)
        (none)
      ]? @type
      (_
        [
          (identifier)
          (none)
        ]? @type
        (_
          [
            (identifier)
            (none)
          ]? @type)))))
(class_definition
  name: (identifier) @type.class.definition)
(class_definition
  superclasses: (argument_list
    (identifier) @type))
(function_definition
  name: (identifier) @function.definition)
(call
  function: (identifier) @function.call)
(call
  function: (attribute
    attribute: (identifier) @function.method.call))
(class_definition
  body: (block
    (function_definition
      name: (identifier) @function.method.definition)))
(class_definition
  body: (block
    (decorated_definition
      definition: (function_definition
        name: (identifier) @function.method.definition))))
((call
  function: (identifier) @function.builtin.call)
  (#any-of? @function.builtin.call
    "abs" "all" "any" "ascii" "bin" "breakpoint" "bytearray" "callable" "chr" "classmethod"
    "compile" "complex" "delattr" "dir" "divmod" "enumerate" "eval" "exec" "filter" "format"
    "getattr" "globals" "hasattr" "hash" "help" "hex" "id" "input" "isinstance" "issubclass" "iter"
    "len" "locals" "map" "max" "memoryview" "min" "next" "object" "oct" "open" "ord" "pow" "print"
    "property" "range" "repr" "reversed" "round" "setattr" "slice" "sorted" "staticmethod" "sum"
    "super" "type" "vars" "zip" "__import__"))
(call
  function: (attribute
    attribute: (identifier) @constructor.call)
  (#any-of? @constructor.call "__new__" "__init__"))
((call
  function: (identifier) @constructor.call)
  (#any-of? @constructor.call "__new__" "__init__"))
(function_definition
  name: (identifier) @constructor.definition
  (#any-of? @constructor.definition "__new__" "__init__"))
(call
  function: (attribute
    attribute: (identifier) @constructor.call)
  (#match? @constructor.call "^[A-Z]"))
(call
  function: (identifier) @constructor.call
  (#match? @constructor.call "^[A-Z]"))
((identifier) @type.builtin
  (#any-of? @type.builtin "bool" "bytes" "dict" "float" "frozenset" "int" "list" "set" "str" "tuple"))
((identifier) @type.builtin
  (#any-of? @type.builtin
    "BaseException" "Exception" "ArithmeticError" "BufferError" "LookupError" "AssertionError"
    "AttributeError" "EOFError" "FloatingPointError" "GeneratorExit" "ImportError"
    "ModuleNotFoundError" "IndexError" "KeyError" "KeyboardInterrupt" "MemoryError" "NameError"
    "NotImplementedError" "OSError" "OverflowError" "RecursionError" "ReferenceError" "RuntimeError"
    "StopIteration" "StopAsyncIteration" "SyntaxError" "IndentationError" "TabError" "SystemError"
    "SystemExit" "TypeError" "UnboundLocalError" "UnicodeError" "UnicodeEncodeError"
    "UnicodeDecodeError" "UnicodeTranslateError" "ValueError" "ZeroDivisionError" "EnvironmentError"
    "IOError" "WindowsError" "BlockingIOError" "ChildProcessError" "ConnectionError"
    "BrokenPipeError" "ConnectionAbortedError" "ConnectionRefusedError" "ConnectionResetError"
    "FileExistsError" "FileNotFoundError" "InterruptedError" "IsADirectoryError"
    "NotADirectoryError" "PermissionError" "ProcessLookupError" "TimeoutError" "Warning"
    "UserWarning" "DeprecationWarning" "PendingDeprecationWarning" "SyntaxWarning" "RuntimeWarning"
    "FutureWarning" "ImportWarning" "UnicodeWarning" "BytesWarning" "ResourceWarning"))
((identifier) @constant
  (#match? @constant "^_*[A-Z][A-Z\\d_]*$"))
(escape_sequence) @constant.character.escape
(escape_interpolation) @constant.character.escape
[
  (true)
  (false)
] @constant.builtin.boolean
(integer) @constant.numeric.integer
(float) @constant.numeric.float
(comment) @comment
(string) @string
(type_alias_statement
  .
  (type
    (identifier) @type.definition))
((assignment
  left: (identifier) @type.definition
  right: (call
    function: (identifier) @_func))
  (#any-of? @_func "TypeVar" "NewType" "ParamSpec" "TypeVarTuple"))
((assignment
  left: (identifier) @type.definition
  type: (type
    (identifier) @_ann))
  (#eq? @_ann "TypeAlias"))
(decorator
  (identifier) @attribute)
(decorator
  (attribute
    attribute: (identifier) @attribute))
(decorator
  (call
    function: (identifier) @attribute))
(decorator
  (call
    function: (attribute
      attribute: (identifier) @attribute)))
[
  "rule"
  "checkpoint"
  "module"
] @keyword
(module
  (directive
    name: _ @keyword))
((_)
  body: (_
    (directive
      name: _ @label)))
(rule_definition
  name: (identifier) @type)
(module_definition
  name: (identifier) @type)
(checkpoint_definition
  name: (identifier) @type)
(rule_import
  "use" @keyword.control.import
  "rule" @keyword.control.import
  "from" @keyword.control.import
  "exclude"? @keyword.control.import
  "as"? @keyword.control.import
  "with"? @keyword.control.import)
(rule_inheritance
  "use" @keyword
  "rule" @keyword
  "with" @keyword)
(wildcard
  (identifier) @variable)
(wildcard
  (flag) @variable.parameter.builtin)
((identifier) @variable.builtin
  (#any-of? @variable.builtin "checkpoints" "config" "gather" "rules" "scatter" "workflow"))
((wildcard
  (identifier) @label)
  (#any-of? @label "input" "log" "output" "params" "resources" "threads" "wildcards"))
((wildcard
  (attribute
    object: (identifier) @label))
  (#any-of? @label "input" "log" "output" "params" "resources" "threads" "wildcards"))
((wildcard
  (subscript
    value: (identifier) @label))
  (#any-of? @label "input" "log" "output" "params" "resources" "threads" "wildcards"))
((identifier) @label
  (#any-of? @label "input" "log" "output" "params" "resources" "threads" "wildcards"))
