; From Mitos, under the Mozilla Public License 2.0, without comments.
(line_comment) @comment
(block_comment) @comment
(doc_comment) @comment.block.documentation
(module_doc_comment) @comment.block.documentation
(num_lit) @constant.numeric.integer
(scientific_lit) @constant.numeric.float
(char_lit) @constant.character
(str_lit) @string
(raw_string) @string.special
(interpolated_str) @string
(escape_sequence) @constant.character.escape
(name_lit) @string.special.symbol
(true_const) @constant.builtin.boolean
(false_const) @constant.builtin.boolean
(sorry) @keyword.control.exception
(type_const) @type.builtin
(sort_const) @type.builtin
(prop_const) @type.builtin
(identifier) @variable
(hole) @variable.builtin
(synth_hole) @variable.builtin
(named_hole
  (identifier) @variable.builtin)
(def
  name: (identifier) @function)
(theorem
  name: (identifier) @function)
(abbrev
  name: (identifier) @function)
(opaque
  name: (identifier) @function)
(constant
  name: (identifier) @function)
(axiom
  name: (identifier) @function)
(instance
  name: (identifier) @function)
(structure
  name: (identifier) @type)
(inductive
  name: (identifier) @type)
(ctor
  name: (identifier) @constructor)
(ctor_alt
  name: (identifier) @constructor)
(field
  name: (identifier) @variable.other.member)
(namespace
  name: (identifier) @namespace)
(section
  name: (identifier) @namespace)
(end
  name: (identifier) @namespace)
(universe
  name: (identifier) @type.parameter)
(import
  name: (identifier) @namespace)
(open
  namespace: (identifier) @namespace)
(open
  only: (identifier) @function)
(open
  scoped: (identifier) @namespace)
(export
  namespace: (identifier) @namespace)
(export
  only: (identifier) @function)
(attributes
  name: (identifier) @attribute)
(proj
  field: (identifier) @variable.other.member)
(proj
  field: (num_lit) @constant.numeric.integer)
(paren
  arg_name: (identifier) @variable.parameter)
(app
  fn: (identifier) @function)
((_
  type: [
    (identifier) @type
    (_
      (identifier) @type)
    (_
      (_
        (identifier) @type))
    (_
      (_
        (_
          (identifier) @type)))
    (_
      (_
        (_
          (_
            (identifier) @type))))
    (_
      (_
        (_
          (_
            (_
              (identifier) @type)))))
    (_
      (_
        (_
          (_
            (_
              (_
                (identifier) @type))))))
    (_
      (_
        (_
          (_
            (_
              (_
                (_
                  (identifier) @type)))))))
    (_
      (_
        (_
          (_
            (_
              (_
                (_
                  (_
                    (identifier) @type))))))))
    (_
      (_
        (_
          (_
            (_
              (_
                (_
                  (_
                    (_
                      (identifier) @type)))))))))
    (_
      (_
        (_
          (_
            (_
              (_
                (_
                  (_
                    (_
                      (_
                        (identifier) @type))))))))))
    (_
      (_
        (_
          (_
            (_
              (_
                (_
                  (_
                    (_
                      (_
                        (_
                          (identifier) @type)))))))))))
    (_
      (_
        (_
          (_
            (_
              (_
                (_
                  (_
                    (_
                      (_
                        (_
                          (_
                            (identifier) @type))))))))))))
    (_
      (_
        (_
          (_
            (_
              (_
                (_
                  (_
                    (_
                      (_
                        (_
                          (_
                            (_
                              (identifier) @type)))))))))))))
    (_
      (_
        (_
          (_
            (_
              (_
                (_
                  (_
                    (_
                      (_
                        (_
                          (_
                            (_
                              (_
                                (identifier) @type))))))))))))))
    (_
      (_
        (_
          (_
            (_
              (_
                (_
                  (_
                    (_
                      (_
                        (_
                          (_
                            (_
                              (_
                                (_
                                  (identifier) @type)))))))))))))))
    (_
      (_
        (_
          (_
            (_
              (_
                (_
                  (_
                    (_
                      (_
                        (_
                          (_
                            (_
                              (_
                                (_
                                  (_
                                    (identifier) @type))))))))))))))))
  ])
  (#match? @type "(^|\\.)[A-Zℕℤℚℝℂ][^.»]*$"))
(moduleTk) @keyword.control.import
(prelude) @keyword.control.import
(public) @keyword.control.import
(meta) @keyword.control.import
(all) @keyword.control.import
"import" @keyword.control.import
(public_section) @keyword.control.import
[
  "namespace"
  "section"
  "end"
] @keyword
[
  "def"
  "theorem"
  "example"
  "abbrev"
  "instance"
  "axiom"
  "opaque"
  "constant"
  "structure"
  "inductive"
  "class"
] @keyword
[
  "variable"
  "universe"
  "universes"
  "open"
  "export"
  "extends"
  "deriving"
  "where"
] @keyword
[
  "noncomputable"
  "partial"
  "nonrec"
  "private"
  "protected"
  "unsafe"
  "mut"
  "scoped"
  "local"
] @keyword.storage.modifier
[
  "#check"
  "#eval"
  "#print"
  "#reduce"
] @keyword.directive
[
  "fun"
  "λ"
] @keyword.function
[
  "let"
  "have"
  "show"
  "from"
] @keyword
[
  "if"
  "then"
  "else"
] @keyword.control.conditional
[
  "match"
  "with"
] @keyword.control.conditional
[
  "by"
  "do"
] @keyword
[
  "forall"
  "∀"
  "exists"
  "∃"
] @keyword.operator
[
  "→"
  "->"
  "↔"
  "<->"
  "↦"
  "=>"
  "∨"
  "||"
  "∧"
  "&&"
  "¬"
  "!"
  "="
  "≠"
  "!="
  "<"
  "≤"
  "<="
  ">"
  "≥"
  ">="
  "∈"
  "∉"
  "⊆"
  "⊂"
  "⊇"
  "⊃"
  "≡"
  "≢"
  "~"
  "≃"
  "≅"
  "::"
  "++"
  "+"
  "-"
  "*"
  "/"
  "%"
  "∪"
  "∩"
  "\\"
  "^"
  "∘"
  "|>"
  "<|"
  ">>"
  "<<"
  ">>>"
  "<<<"
  ">>="
  "=<<"
  "<$>"
  "<*>"
  "<|>"
  "<&>"
  "&&&"
  "|||"
  "^^^"
  "←"
  "<-"
] @operator
[
  ":="
  ":"
] @operator
[
  ","
  ";"
  "|"
] @punctuation.delimiter
[
  "("
  ")"
  "{"
  "}"
  "["
  "]"
  "⟨"
  "⟩"
  "⦃"
  "⦄"
  "{{"
  "}}"
] @punctuation.bracket
[
  "@["
  "]"
] @attribute
[
  "`"
  "'"
  "\""
  "s!\""
  "m!\""
] @string
