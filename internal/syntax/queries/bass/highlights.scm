; From Mitos, under the Mozilla Public License 2.0, without comments.
(comment) @comment.line
[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket
[
  (ignore)
  (null)
] @constant.builtin
(boolean) @constant.builtin.boolean
(number) @constant.numeric.integer
(string) @string
(string
  (escape_sequence) @constant.character.escape)
(keyword) @string.special.symbol
(command) @string.special.path
(path) @string.special.path
(list
  .
  (symbol) @function)
(cons
  (symbol) @variable)
(scope
  (symbol) @variable)
(symbind
  .
  (symbol) @variable)
(list
  .
  (symbol) @keyword.control.conditional
  (#match? @keyword.control.conditional "^(if|case|cond|when)$"))
(cons
  .
  (symbol) @keyword.control.conditional
  (#match? @keyword.control.conditional "^(if|case|cond|when)$"))
(list
  .
  (symbol) @keyword.control.repeat
  (#match? @keyword.control.repeat "^(each)$"))
(cons
  .
  (symbol) @keyword.control.repeat
  (#match? @keyword.control.repeat "^(each)$"))
(list
  .
  (symbol) @label
  (#match? @label "^(def|defop|defn)$"))
(cons
  .
  (symbol) @label
  (#match? @label "^(def|defop|defn)$"))
(list
  .
  (symbol) @function.builtin
  (#match? @function.builtin
    "^(dump|mkfs|json|log|error|now|cons|wrap|unwrap|eval|make-scope|bind|meta|with-meta|null\\?|ignore\\?|boolean\\?|number\\?|string\\?|symbol\\?|scope\\?|sink\\?|source\\?|list\\?|pair\\?|applicative\\?|operative\\?|combiner\\?|path\\?|empty\\?|thunk\\?|\\+|\\*|quot|-|max|min|=|>|>=|<|<=|list->source|across|emit|next|reduce-kv|assoc|symbol->string|string->symbol|str|substring|trim|scope->list|string->fs-path|string->cmd-path|string->dir|subpath|path-name|path-stem|with-image|with-dir|with-args|with-cmd|with-stdin|with-env|with-insecure|with-label|with-port|with-tls|with-mount|thunk-cmd|thunk-args|resolve|start|addr|wait|read|cache-dir|binds\\?|recall-memo|store-memo|mask|list|list\\*|first|rest|length|second|third|map|map-pairs|foldr|foldl|append|filter|conj|list->scope|merge|apply|id|always|vals|keys|memo|succeeds\\?|run|last|take|take-all|insecure!|from|cd|wrap-cmd|mkfile|path-base|not)$"))
(cons
  .
  (symbol) @function.builtin
  (#match? @function.builtin
    "^(dump|mkfs|json|log|error|now|cons|wrap|unwrap|eval|make-scope|bind|meta|with-meta|null\\?|ignore\\?|boolean\\?|number\\?|string\\?|symbol\\?|scope\\?|sink\\?|source\\?|list\\?|pair\\?|applicative\\?|operative\\?|combiner\\?|path\\?|empty\\?|thunk\\?|\\+|\\*|quot|-|max|min|=|>|>=|<|<=|list->source|across|emit|next|reduce-kv|assoc|symbol->string|string->symbol|str|substring|trim|scope->list|string->fs-path|string->cmd-path|string->dir|subpath|path-name|path-stem|with-image|with-dir|with-args|with-cmd|with-stdin|with-env|with-insecure|with-label|with-port|with-tls|with-mount|thunk-cmd|thunk-args|resolve|start|addr|wait|read|cache-dir|binds\\?|recall-memo|store-memo|mask|list|list\\*|first|rest|length|second|third|map|map-pairs|foldr|foldl|append|filter|conj|list->scope|merge|apply|id|always|vals|keys|memo|succeeds\\?|run|last|take|take-all|insecure!|from|cd|wrap-cmd|mkfile|path-base|not)$"))
(list
  .
  (symbol) @function.macro
  (#match? @function.macro
    "^(op|fn|current-scope|quote|let|provide|module|or|and|->|curryfn|for|\\$|linux)$"))
(cons
  .
  (symbol) @function.macro
  (#match? @function.macro
    "^(op|fn|current-scope|quote|let|provide|module|or|and|->|curryfn|for|\\$|linux)$"))
(list
  .
  (symbol) @keyword
  (#match? @keyword "^(do|doc)$"))
(cons
  .
  (symbol) @keyword
  (#match? @keyword "^(do|doc)$"))
(list
  .
  (symbol) @keyword.control.import
  (#match? @keyword.control.import "^(use|import|load)$"))
(cons
  .
  (symbol) @keyword.control.import
  (#match? @keyword.control.import "^(use|import|load)$"))
(list
  (symbol) @operator
  (#match? @operator "&"))
(cons
  (symbol) @operator
  (#match? @operator "&"))
(list
  .
  (symbol) @function.macro
  (#eq? @function.macro "->")
  .
  (symbol) @variable.parameter
  (symbol) @function)
(list
  .
  (symbol) @function.macro
  (#eq? @function.macro "->")
  .
  (_)
  (symbol) @function)
