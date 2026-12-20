; From Mitos, under the Mozilla Public License 2.0, without comments.
(identifier) @variable
(storage_class) @keyword.storage
(function_declaration
  (identifier) @function.definition)
(call_expression
  (identifier) @function.call)
(call_expression
  (type
    (identifier) @function.call))
(property_expression
  (identifier) @variable.other.member .)
(module_fqn) @namespace
[
  (abstract)
  (alias)
  (align)
  (asm)
  (assert)
  (auto)
  (cast)
  (const)
  (debug)
  (delete)
  (deprecated)
  (export)
  (extern)
  (final)
  (immutable)
  (in)
  (inout)
  (invariant)
  (is)
  (lazy)
  (mixin)
  (module)
  (new)
  (nothrow)
  (out)
  (override)
  (package)
  (pragma)
  (private)
  (protected)
  (public)
  (pure)
  (ref)
  (scope)
  (shared)
  (static)
  (super)
  (synchronized)
  (template)
  (this)
  (throw)
  (typeid)
  (typeof)
  (unittest)
  (version)
  (with)
  (gshared)
  (traits)
  (vector)
  (parameters_)
] @keyword
[
  (class)
  (struct)
  (interface)
  (union)
  (enum)
  (function)
  (delegate)
] @keyword.storage.type
[
  (break)
  (case)
  (catch)
  (continue)
  (do)
  (default)
  (finally)
  (else)
  (goto)
  (if)
  (switch)
  (try)
] @keyword.control
(return) @keyword.control.return
(import) @keyword.control.import
[
  (for)
  (foreach)
  (foreach_reverse)
  (while)
] @keyword.control.repeat
[
  (not_in)
  (not_is)
  "/="
  "/"
  ".."
  "..."
  "&"
  "&="
  "&&"
  "|"
  "|="
  "||"
  "-"
  "-="
  "--"
  "+"
  "+="
  "++"
  "<"
  "<="
  "<<"
  "<<="
  ">"
  ">="
  ">>="
  ">>>="
  ">>"
  ">>>"
  "!"
  "!="
  "?"
  "$"
  "="
  "=="
  "*"
  "*="
  "%"
  "%="
  "^"
  "^="
  "^^"
  "^^="
  "~"
  "~="
  "@"
  "=>"
] @operator
(identity_expression
  (in) @operator)
(identity_expression
  (is) @operator)
[
  "("
  ")"
  "["
  "]"
] @punctuation.bracket
[
  ";"
  "."
  ":"
  ","
] @punctuation.delimiter
[
  (true)
  (false)
] @constant.builtin.boolean
(null) @constant.builtin
(special_keyword) @constant.builtin
(directive) @keyword.directive
(shebang) @keyword.directive
(comment) @comment
[
  (void)
  (bool)
  (byte)
  (ubyte)
  (char)
  (short)
  (ushort)
  (wchar)
  (dchar)
  (int)
  (uint)
  (long)
  (ulong)
  (real)
  (double)
  (noreturn)
  (size_t)
  (ptrdiff_t)
] @type.builtin
[
  (cent)
  (ucent)
  (ireal)
  (idouble)
  (ifloat)
  (creal)
  (double)
  (cfloat)
] @warning
(named_argument
  (identifier) @variable.parameter)
(label
  (identifier) @label)
(goto_statement
  (goto) @keyword
  (identifier) @label)
(string_literal) @string
(escape_sequence) @constant.character.escape
(interpolation_expression) @none
(int_literal) @constant.numeric.integer
(float_literal) @constant.numeric.float
(char_literal) @constant.character
(at_attribute) @attribute
(end_file) @variable
