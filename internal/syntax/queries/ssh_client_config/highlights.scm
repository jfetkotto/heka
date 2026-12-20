; From the grammar ssh_config, under its licence, with the names of scopes changed.
(string) @string
(pattern) @string.regexp
(token) @string.special.symbol
(uri) @markup.link.url
(comment) @comment
[
  (number)
  (bytes)
  (time)
] @constant.numeric
[
  (kex)
  (mac)
  (cipher)
  (key_sig)
] @string.special
[
  "yes" "no"
  "ask" "auto"
  "none" "any"
  "always"
  "autoask"
  "md5" "sha256"
  "unbound" "host-bound"
  "force"
  "subsystem" "default"
  "accept-new" "off"
  "point-to-point" "ethernet"
  (ipqos)
  (verbosity)
  (facility)
  (authentication)
] @constant.builtin
[ "Host" "Match" ] @namespace
(parameter keyword: _ @keyword)
(host_declaration argument: _ @tag)
(match_declaration
  (condition criteria: _ @variable.parameter))
"all" @variable.parameter
[
  "SSH_AUTH_SOCK"
  (variable)
] @constant
[ "${" "}" ] @punctuation.special
[ "\"" "," ":" "@" ] @punctuation.delimiter
[ "=" "!" "+" "-" "^" ] @operator
[ "*" "?" ] @constant.character.escape
