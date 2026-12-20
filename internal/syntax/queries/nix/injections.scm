; From Mitos, under the Mozilla Public License 2.0, without comments.
((comment) @injection.content
  (#set! injection.language "comment"))
(((comment) @injection.language
  .
  (indented_string_expression
    (string_fragment) @injection.content))
  (#set! injection.combined))
((binding
  attrpath: (attrpath
    (identifier) @_path)
  expression: (indented_string_expression
    (string_fragment) @injection.content))
  (#eq? @_path "testScript")
  (#set! injection.language "python")
  (#set! injection.combined))
((binding
  attrpath: (attrpath
    (identifier) @_path)
  expression: (let_expression
    body: (indented_string_expression
      (string_fragment) @injection.content)))
  (#eq? @_path "testScript")
  (#set! injection.language "python")
  (#set! injection.combined))
((binding
  attrpath: (attrpath
    (identifier) @_path)
  expression: [
    (indented_string_expression
      (string_fragment) @injection.content)
    (binary_expression
      (indented_string_expression
        (string_fragment) @injection.content))
  ])
  (#match? @_path
    "(^\\w*Phase|command|(pre|post)\\w*|(.*\\.)?\\w*([sS]cript|[hH]ook)|(.*\\.)?startup)$")
  (#set! injection.language "bash")
  (#set! injection.combined))
((apply_expression
  function: (_) @_func
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_func "(^|\\.)(match|split)$")
  (#set! injection.language "regex")
  (#set! injection.combined))
((apply_expression
  function: (_) @_func
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_func "(^|\\.)fromJSON$")
  (#set! injection.language "json")
  (#set! injection.combined))
((apply_expression
  function: (_) @_func
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_func "(^|\\.)fromTOML$")
  (#set! injection.language "toml")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_func)
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_func "(^|\\.)writeShellScript(Bin)?$")
  (#set! injection.language "bash")
  (#set! injection.combined))
(apply_expression
  (apply_expression
    function: (apply_expression
      function: (_) @_func))
  argument: (indented_string_expression
    (string_fragment) @injection.content)
  (#match? @_func "(^|\\.)runCommand(((No)?(CC))?(Local)?)?$")
  (#set! injection.language "bash")
  (#set! injection.combined))
(apply_expression
  function: (_) @_func
  argument: (_
    (_)*
    (_
      (_)*
      (binding
        attrpath: (attrpath
          (identifier) @_path)
        expression: (indented_string_expression
          (string_fragment) @injection.content))))
  (#match? @_func "(^|\\.)writeShellApplication$")
  (#match? @_path "^text$")
  (#set! injection.language "bash")
  (#set! injection.combined))
(apply_expression
  function: (_) @_func
  argument: (_
    (_)*
    (_
      (_)*
      (binding
        attrpath: (attrpath
          (identifier) @_path)
        expression: (let_expression
          body: (indented_string_expression
            (string_fragment) @injection.content)))))
  (#match? @_func "(^|\\.)writeShellApplication$")
  (#match? @_path "^text$")
  (#set! injection.language "bash")
  (#set! injection.combined))
((apply_expression
  function: [
    (variable_expression
      (identifier) @_func)
    (select_expression
      attrpath: (attrpath
        attr: (identifier) @_func .))
  ]
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_func "^literalExpression(Prefix)?$")
  (#set! injection.language "nix")
  (#set! injection.combined))
((apply_expression
  function: [
    (variable_expression
      (identifier) @_func)
    (select_expression
      attrpath: (attrpath
        attr: (identifier) @_func .))
  ]
  argument: (string_expression
    (string_fragment) @injection.content))
  (#match? @_func "^literalExpression(Prefix)?$")
  (#set! injection.language "nix"))
((apply_expression
  function: (apply_expression
    function: (_) @_func)
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_func "(^|\\.)writeC(Bin)?$")
  (#set! injection.language "c")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: [
      (_) @_func
      (apply_expression
        function: (_) @_func)
    ])
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_func "(^|\\.)write[BD]ash(Bin)?$")
  (#set! injection.language "bash")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: [
      (_) @_func
      (apply_expression
        function: (_) @_func)
    ])
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_func "(^|\\.)writeFish(Bin)?$")
  (#set! injection.language "fish")
  (#set! injection.combined))
(apply_expression
  (apply_expression
    function: (apply_expression
      function: (_) @_func))
  argument: (indented_string_expression
    (string_fragment) @injection.content)
  (#match? @_func "(^|\\.)writeRust(Bin)?$")
  (#set! injection.language "rust")
  (#set! injection.combined))
(apply_expression
  (apply_expression
    function: (apply_expression
      function: (_) @_func))
  argument: (indented_string_expression
    (string_fragment) @injection.content)
  (#match? @_func "(^|\\.)writeHaskell(Bin)?$")
  (#set! injection.language "haskell")
  (#set! injection.combined))
(apply_expression
  (apply_expression
    function: (apply_expression
      function: (_) @_func))
  argument: (indented_string_expression
    (string_fragment) @injection.content)
  (#match? @_func "(^|\\.)writeNim(Bin)?$")
  (#set! injection.language "nim")
  (#set! injection.combined))
(apply_expression
  (apply_expression
    function: (apply_expression
      function: (_) @_func))
  argument: (indented_string_expression
    (string_fragment) @injection.content)
  (#match? @_func "(^|\\.)writeJS(Bin)?$")
  (#set! injection.language "javascript")
  (#set! injection.combined))
(apply_expression
  (apply_expression
    function: (apply_expression
      function: (_) @_func))
  argument: (indented_string_expression
    (string_fragment) @injection.content)
  (#match? @_func "(^|\\.)writePerl(Bin)?$")
  (#set! injection.language "perl")
  (#set! injection.combined))
(apply_expression
  (apply_expression
    function: (apply_expression
      function: (_) @_func))
  argument: (indented_string_expression
    (string_fragment) @injection.content)
  (#match? @_func "(^|\\.)write(Python|PyPy)[23](Bin)?$")
  (#set! injection.language "python")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: [
      (_) @_func
      (apply_expression
        function: (_) @_func)
    ])
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_func "(^|\\.)writeNu(Bin)?$")
  (#set! injection.language "nu")
  (#set! injection.combined))
(apply_expression
  (apply_expression
    function: (apply_expression
      function: (_) @_func))
  argument: (indented_string_expression
    (string_fragment) @injection.content)
  (#match? @_func "(^|\\.)writeRuby(Bin)?$")
  (#set! injection.language "ruby")
  (#set! injection.combined))
(apply_expression
  (apply_expression
    function: (apply_expression
      function: (_) @_func))
  argument: (indented_string_expression
    (string_fragment) @injection.content)
  (#match? @_func "(^|\\.)writeLua(Bin)?$")
  (#set! injection.language "lua")
  (#set! injection.combined))
(apply_expression
  (apply_expression
    function: (apply_expression
      function: (_) @_func))
  argument: (indented_string_expression
    (string_fragment) @injection.content)
  (#match? @_func "(^|\\.)writeNginxConfig$")
  (#set! injection.language "nginx")
  (#set! injection.combined))
(apply_expression
  (apply_expression
    function: (apply_expression
      function: (_) @_func))
  argument: (indented_string_expression
    (string_fragment) @injection.content)
  (#match? @_func "(^|\\.)writeGuile(Bin)?$")
  (#set! injection.language "scheme")
  (#set! injection.combined))
(apply_expression
  (apply_expression
    function: (apply_expression
      function: (_) @_func))
  argument: (indented_string_expression
    (string_fragment) @injection.content)
  (#match? @_func "(^|\\.)writeBabashka(Bin)?$")
  (#set! injection.language "clojure")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(sh|bash)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "bash")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(py)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "python")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(html|htm)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "html")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(css)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "css")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(js|mjs|cjs)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "javascript")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(ts|mts|cts)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "typescript")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(json)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "json")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(yml|yaml)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "yaml")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(toml)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "toml")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(lua)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "lua")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(nix)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "nix")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(xml)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "xml")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(md)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "markdown")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_inner_func
    argument: (string_expression
      (string_fragment) @_filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_filename "\\.(sql)$")
  (#not-match? @_inner_func
    "(^|\\.)(removeSuffix|hasSuffix|hasPrefix|removePrefix|trace|throw|warn|warnIf|abort|assertMsg|seq|deepSeq|writeShellScript|writeShellScriptBin|runCommand|runCommandLocal|runCommandCC|runCommandNoCC)$")
  (#set! injection.language "sql")
  (#set! injection.combined))
((apply_expression
  function: (apply_expression
    function: (_) @_func
    argument: (string_expression
      (string_fragment) @injection.filename))
  argument: (indented_string_expression
    (string_fragment) @injection.content))
  (#match? @_func "(^|\\.)write(Text|Script(Bin)?)$")
  (#set! injection.combined))
((indented_string_expression
  (string_fragment) @injection.shebang @injection.content)
  (#set! injection.combined))
