; From Mitos, under the Mozilla Public License 2.0, without comments.
; Changed: 10 patterns, for nodes that the grammar heka uses does not have.
(identifier) @variable
(attribute
  attribute: (identifier) @variable.other.member)
((identifier) @constant
  (#match? @constant "^_*[A-Z][A-Z\\d_]*$"))
((identifier) @type
  (#match? @type "^[A-Z]"))
(none) @constant.builtin
[
  (true)
  (false)
] @constant.builtin.boolean
(integer) @constant.numeric.integer
(float) @constant.numeric.float
(comment) @comment
(string) @string
(escape_sequence) @constant.character.escape
(module
  .
  (string) @comment.block.documentation)
(function_definition
  body: (block
    .
    (string) @comment.block.documentation))
(struct_definition
  body: (block
    .
    (string) @comment.block.documentation))
(trait_definition
  body: (block
    .
    (string) @comment.block.documentation))
(extension_definition
  body: (block
    .
    (string) @comment.block.documentation))
(dotted_name
  (identifier)* @namespace)
(aliased_import
  (identifier) @namespace)
(call
  function: (attribute
    attribute: (identifier) @function.method.call))
(call
  function: (identifier) @function.call)
((call
  function: (identifier) @function.builtin.call)
  (#match? @function.builtin.call
    "^(abs|all|always_inline|any|ascii|bin|bool|breakpoint|bytearray|bytes|callable|chr|classmethod|compile|complex|constrained|delattr|dict|dir|divmod|enumerate|eval|exec|filter|float|format|frozenset|getattr|globals|hasattr|hash|help|hex|id|input|int|isinstance|issubclass|iter|len|list|locals|map|max|memoryview|min|next|object|oct|open|ord|pow|print|property|range|repr|reversed|round|set|setattr|slice|sorted|staticmethod|str|sum|super|tuple|type|unroll|vars|zip|__mlir_attr|__mlir_op|__mlir_type|__import__)$"))
[
  "def"
  "lambda"
] @keyword.function
(call
  function: (attribute
    attribute: (identifier) @constructor.call)
  (#match? @constructor.call "^[A-Z]"))
(call
  function: (identifier) @constructor.call
  (#match? @constructor.call "^[A-Z]"))
(function_definition
  name: (identifier) @function.definition)
(function_definition
  name: (identifier) @constructor.definition
  (#match? @constructor.definition "^(__new__|__init__|__moveinit__|__copyinit__)$"))
(decorator
  (identifier) @function)
(decorator
  (attribute
    attribute: (identifier) @function))
(decorator
  (call
    function: (attribute
      attribute: (identifier) @function.call)))
((identifier) @variable.builtin
  (#match? @variable.builtin "^(self|cls)$"))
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
((identifier) @type.builtin
  (#match? @type.builtin "^(bool|bytes|dict|float|frozenset|int|list|set|str|tuple)$"))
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
(struct_definition
  name: (identifier) @type)
(struct_definition
  superclasses: (argument_list
    (identifier) @type))
[
  ","
  "."
  ":"
  ";"
  (ellipsis)
] @punctuation.delimiter
(interpolation
  "{" @punctuation.special
  "}" @punctuation.special) @embedded
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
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
[
  "as"
  "__as"
  "assert"
  "await"
  "__await"
  "from"
  "pass"
  "with"
] @keyword.control
[
  "if"
  "elif"
  "else"
  "case"
  "guard"
  "__guard"
] @keyword.control.conditional
[
  "while"
  "for"
  "break"
  "continue"
] @keyword.control.repeat
[
  "return"
  "yield"
] @keyword.control.return
[
  "raise"
  "raises"
  "try"
  "except"
  "finally"
] @keyword.control.exception
(raise_statement
  "from" @keyword.control.exception)
"import" @keyword.control.import
(for_statement
  "in" @keyword.control)
(for_in_clause
  "in" @keyword.control)
[
  "async"
  "__async"
  "class"
  "struct"
  "enum"
  "__enum"
  "union"
  "__union"
  "trait"
  "comptime"
  "where"
  "capturing"
  "deinit"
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
"var" @keyword.storage
[
  "read"
  "mut"
  "ref"
  "var"
  "comptime"
  "__accesses"
] @keyword.storage.modifier
((identifier) @type.builtin
  (#match? @type.builtin
    "^(BaseException|Exception|ArithmeticError|BufferError|LookupError|AssertionError|AttributeError|EOFError|FloatingPointError|GeneratorExit|ImportError|ModuleNotFoundError|IndexError|KeyError|KeyboardInterrupt|MemoryError|NameError|NotImplementedError|OSError|OverflowError|RecursionError|ReferenceError|RuntimeError|StopIteration|StopAsyncIteration|SyntaxError|IndentationError|TabError|SystemError|SystemExit|TypeError|UnboundLocalError|UnicodeError|UnicodeEncodeError|UnicodeDecodeError|UnicodeTranslateError|ValueError|ZeroDivisionError|EnvironmentError|IOError|WindowsError|BlockingIOError|ChildProcessError|ConnectionError|BrokenPipeError|ConnectionAbortedError|ConnectionRefusedError|ConnectionResetError|FileExistsError|FileNotFoundError|InterruptedError|IsADirectoryError|NotADirectoryError|PermissionError|ProcessLookupError|TimeoutError|Warning|UserWarning|DeprecationWarning|PendingDeprecationWarning|SyntaxWarning|RuntimeWarning|FutureWarning|ImportWarning|UnicodeWarning|BytesWarning|ResourceWarning)$"))
(trait_definition
  name: (identifier) @type)
(extension_definition
  name: (identifier) @type)
(convention_parameter
  (identifier) @variable.parameter)
(struct_superclasses (identifier) @type)
(struct_definition body: (block . (expression_statement (string) @comment.block.documentation)))
