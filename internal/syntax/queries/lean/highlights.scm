; From the grammar lean, under its licence, with the names of scopes changed.
(directive_name) @function.macro
(string_literal) @string
(character_literal) @constant.character
(numeric_literal) @constant.numeric
(operator) @operator
[
  (line_comment)
  (block_comment)
  (doc_comment)
  (module_doc_comment)
] @comment
[
  "module"
  "prelude"
  "import"
  "namespace"
  "section"
  "end"
  "mutual"
  "def"
  "abbrev"
  "opaque"
  "theorem"
  "lemma"
  "axiom"
  "constant"
  "instance"
  "structure"
  "class"
  "inductive"
  "coinductive"
  "example"
  "deriving"
  "syntax"
  "macro"
  "macro_rules"
  "notation"
  "infix"
  "infixl"
  "infixr"
  "prefix"
  "postfix"
  "elab"
  "elab_rules"
  "open"
  "export"
  "variable"
  "variables"
  "include"
  "omit"
  "universe"
  "universes"
  "set_option"
  "attribute"
  "initialize"
  "builtin_initialize"
  "private"
  "public"
  "protected"
  "noncomputable"
  "partial"
  "unsafe"
  "meta"
  "nonrec"
  "local"
  "scoped"
] @keyword
(definition_declaration name: (identifier) @function)
(theorem_declaration name: (identifier) @function)
(axiom_declaration name: (identifier) @constant)
(structure_declaration name: (identifier) @type)
(inductive_declaration name: (identifier) @type)
(namespace_declaration name: (identifier) @namespace)
(section_declaration name: (identifier) @namespace)
