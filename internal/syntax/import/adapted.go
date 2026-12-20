package main

import "strings"

// adapted is mostly for the languages where the grammar of gotreesitter is used, but
// has other names for things than that of Mitos: pairs of names to replace in
// the queries, and patterns to add to the highlights or leave out.
var adapted = map[string]struct {
	names   *strings.Replacer
	added   string
	without string // leaves out the patterns that have this
}{
	// fish in the settings of niri: so many wildcards take a minute to compile.
	"kdl":      {without: "@_executable"},
	"rescript": {names: strings.NewReplacer("(line_comment)", "(comment)", "(block_comment)", "(comment)")},
	"scss":     {names: strings.NewReplacer("(single_line_comment)", "(js_comment)")},
	"mojo": {
		names: strings.NewReplacer("(class_definition", "(struct_definition"),
		added: `
(struct_superclasses (identifier) @type)
(struct_definition body: (block . (expression_statement (string) @comment.block.documentation)))`,
	},
	"fish": {added: `
((command argument: (word) @variable.parameter)
  (#match? @variable.parameter "^-"))
((command name: (word) @function.builtin)
  (#any-of? @function.builtin
    "abbr" "alias" "and" "argparse" "begin" "bg" "bind" "block" "break" "breakpoint" "builtin"
    "case" "cd" "command" "commandline" "complete" "contains" "continue" "count" "disown" "echo"
    "else" "emit" "end" "eval" "exec" "exit" "false" "fg" "for" "function" "functions" "history"
    "if" "isatty" "jobs" "math" "not" "or" "path" "printf" "pwd" "random" "read" "realpath"
    "return" "set" "set_color" "source" "status" "string" "switch" "test" "time" "true" "type"
    "ulimit" "wait" "while"))`},
	"crystal": {added: `
[ (char) (string) (heredoc_content) ] @string
(symbol) @string.special.symbol
(command) @string.special
(regex) @string.regexp
[ (char_escape_sequence) (string_escape_sequence) (regex_escape_sequence) ] @constant.character.escape
[ "private" "protected" ] @keyword`},
}
