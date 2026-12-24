package editor

import (
	"testing"

	"github.com/jfetkotto/heka/internal/syntax"
)

// newTestIn is newTest with a language.
func newTestIn(t testing.TB, lang, s string) *Editor {
	t.Helper()
	e := newTest(t, s)
	e.view.doc.syntax = structure{lang: syntax.Lookup(lang), asked: -1}
	return e
}

func TestObjectKeys(t *testing.T) {
	for _, c := range []struct{ name, lang, in, keys, want string }{
		{"inside function", "go", "package a\nfunc f() {\n\tx(#[1|]#)\n}\n", "mif", "package a\nfunc f() {\n\t#[x(1)|]#\n}\n"},
		{"around function", "go", "package a\nfunc f() {\n\tx(#[1|]#)\n}\n", "maf", "package a\n#[func f() {\n\tx(1)\n}|]#\n"},
		{"function from its name", "go", "package a\nfunc #[f|]#() { x() }\n", "mif", "package a\nfunc f() { #[x()|]# }\n"},
		{"first parameter", "go", "package a\nfunc f(#[a|]# int, b int) {}\n", "maad", "package a\nfunc f(#[b|]# int) {}\n"},
		{"last parameter", "go", "package a\nfunc f(a int, #[b|]# int) {}\n", "maad", "package a\nfunc f(a int#[)|]# {}\n"},
		{"inside parameter", "go", "package a\nfunc f(#[a|]# int, b int) {}\n", "mia", "package a\nfunc f(#[a int|]#, b int) {}\n"},
		{"second block", "go", "package a\nfunc f() { for { #[x|]#() } }\n", "2mib", "package a\nfunc f() { #[for { x() }|]# }\n"},
		{"comments together", "go", "package a\n\n// #[a|]#\n// b\n\n// c\n", "mac", "package a\n\n#[// a\n// b|]#\n\n// c\n"},
		{"one comment", "go", "package a\n\n// a\n// #[b|]#\n", "mic", "package a\n\n// a\n#[// b|]#\n"},
		{"comments in Tcl", "tcl", "# #[a|]#\n# b\n\n# c\n", "mac", "#[# a\n# b|]#\n\n# c\n"},
		{"after an empty line", "c", "// a\n\n// #[b|]#\n", "mac", "// a\n\n#[// b|]#\n"},
		{"in front of one", "python", "# a\n #[ |]#  # b\n", "mac", "#[# a\n    # b|]#\n"},
		{"json entry", "json", `{"a": 1, "b": [#[2|]#, 3]}`, "maed", `{"a": 1, "b": [#[3|]#]}`},
		{"next function", "go", "#[p|]#ackage a\nfunc f() {}\nfunc g() {}\n", "]f", "package a\n#[|func f() {}]#\nfunc g() {}\n"},
		{"two on", "go", "#[p|]#ackage a\nfunc f() {}\nfunc g() {}\n", "2]f", "package a\nfunc f() {}\n#[|func g() {}]#\n"},
		{"and back", "go", "#[p|]#ackage a\nfunc f() {}\nfunc g() {}\n", "]f]f[f", "package a\n#[|func f() {}]#\nfunc g() {}\n"},
		{"extending", "go", "#[p|]#ackage a\nfunc f() {}\nfunc g() {}\n", "v]f]f", "#[package a\nfunc f() {}\nfunc g() {}|]#\n"},
		{"no further", "go", "package a\n#[f|]#unc f() {}\n", "]f", "package a\n#[f|]#unc f() {}\n"},
		{"stale tree", "go", "package a\n#[|]#\n", "ifunc z() { y }<esc>hhmif", "package a\nfunc z() { #[y|]# }\n"},
		{"always", "sv", "module a;\n  always_comb begin\n    #[x|]# = 1;\n  end\nendmodule\n", "2mab", "module a;\n  #[always_comb begin\n    x = 1;\n  end|]#\nendmodule\n"},
		{"port", "sv", "module a (input x, output #[y|]#);\nendmodule\n", "maad", "module a (input x#[)|]#;\nendmodule\n"},
		{"instance", "sv", "module a;\n  b u (.c(#[d|]#), .e);\nendmodule\n", "mai", "module a;\n  #[b u (.c(d), .e);|]#\nendmodule\n"},
		{"module", "sv", "module a;\n  wire #[b|]#;\nendmodule\n", "mit", "module a;\n  #[wire b;|]#\nendmodule\n"},
		{"markdown code", "markdown", "# a\n\n```go\nfunc f() { #[x|]#() }\n```\n", "mif", "# a\n\n```go\nfunc f() { #[x()|]# }\n```\n"},
		{"first type of a group", "go", "package a\ntype (\n\ta struct{ #[x|]# int }\n\tb struct{ y int }\n)\n", "mitd", "package a\ntype (\n\ta struct{ #[ |]#}\n\tb struct{ y int }\n)\n"},
		{"second type of a group", "go", "package a\ntype (\n\ta struct{ x int }\n\tb struct{ #[y|]# int }\n)\n", "mitd", "package a\ntype (\n\ta struct{ x int }\n\tb struct{ #[ |]#}\n)\n"},
		{"from its name", "go", "package a\ntype (\n\ta struct{ x int }\n\t#[b|]# struct{ y int }\n)\n", "mit", "package a\ntype (\n\ta struct{ x int }\n\tb struct{ #[y int|]# }\n)\n"},
		{"instance of several", "sv", "module a;\n  b u (.c(#[d|]#)), v (.e(f));\nendmodule\n", "mii", "module a;\n  b u (#[.c(d)|]#), v (.e(f));\nendmodule\n"},
		{"instance from its name", "sv", "module a;\n  b u (.c(d)), #[v|]# (.e(f));\nendmodule\n", "mii", "module a;\n  b u (.c(d)), v (#[.e(f)|]#);\nendmodule\n"},
		{"instance from the end", "sv", "module a;\n  b u (.c(d)), v (.e(f))#[;|]#\nendmodule\n", "mii", "module a;\n  b u (.c(d)), v (#[.e(f)|]#);\nendmodule\n"},
		{"two out of several", "sv", "module a;\n  module b;\n    c u (.d(#[e|]#)), v (.f(g));\n  endmodule\nendmodule\n", "2mit", "module a;\n  #[module b;\n    c u (.d(e)), v (.f(g));\n  endmodule|]#\nendmodule\n"},
		{"two out of a group", "go", "package a\ntype (\n\ta struct{ x struct{ #[y|]# int } }\n\tb struct{ z int }\n)\n", "2mit", "package a\ntype (\n\ta struct{ #[x struct{ y int }|]# }\n\tb struct{ z int }\n)\n"},
		{"first of a list", "ruby", "def f(#[a|]#a, bb)\nend\n", "miac", "def f(#[|]#, bb)\nend\n"},
		{"all of a function", "elixir", "defmodule M do\n  def #[f|]#(a) do\n    x = a\n    x\n  end\nend\n", "mifd", "defmodule M do\n  def f(a) do\n    #[\n|]#  end\nend\n"},

		{"expand", "go", "package a\nvar z = x(1, #[y|]#y)\n", "<A-o><A-o><A-o>", "package a\nvar z = #[x(1, yy)|]#\n"},
		{"expand and back", "go", "package a\nvar z = x(1, #[y|]#y)\n", "3<A-o>3<A-i>", "package a\nvar z = x(1, #[y|]#y)\n"},
		{"shrink", "go", "package a\nvar z = #[x(1, yy)|]#\n", "<A-i>", "package a\nvar z = #[x|]#(1, yy)\n"},
		{"sibling", "go", "package a\nvar z = x(#[1|]#, yy)\n", "<A-n>", "package a\nvar z = x(1, #[yy|]#)\n"},
		{"after wide spaces", "markdown", "\u3000\u3000#[日|]#本語です a\n", "<A-o>", "\u3000\u3000#[日本語です a|]#\n"},
		{"after a no-break space", "markdown", "\u00a0#[é|]# bé\u00a0\n", "<A-o>d", "\u00a0#[\u00a0|]#\n"},
		{"sibling back", "go", "package a\nvar z = x(1, #[yy|]#)\n", "<A-p>", "package a\nvar z = x(#[1|]#, yy)\n"},

		{"module", "sv", "#[m|]#odule a;\n  wire b;\nendmodule\n", "mm", "module a;\n  wire b;\n#[e|]#ndmodule\n"},
		{"endfunction", "sv", "function int f(int a);\n  return a;\nend#[f|]#unction\n", "mm", "#[f|]#unction int f(int a);\n  return a;\nendfunction\n"},
		{"constructor", "sv", "class a;\n  function new();\n    super.new();\n    #[x|]# = 1;\n  endfunction\nendclass\n", "mif", "class a;\n  function new();\n    #[super.new();\n    x = 1;|]#\n  endfunction\nendclass\n"},
		{"begin and end", "sv", "module a;\n  initial #[b|]#egin\n    x = 1;\n  end\nendmodule\n", "mm", "module a;\n  initial begin\n    x = 1;\n  #[e|]#nd\nendmodule\n"},
		{"bracket in a string", "go", "package a\nvar z = x#[(|]#\")\")\n", "mm", "package a\nvar z = x(\")\"#[)|]#\n"},
		{"extend to the match", "go", "package a\nvar z = x#[(|]#1)\n", "vmm", "package a\nvar z = x#[(1)|]#\n"},

		// Without a language.
		{"match", "", "a #[(|]#b (c) d) e", "mm", "a (b (c) d#[)|]# e"},
		{"match back", "", "a (b (c) d#[)|]# e", "mm", "a #[(|]#b (c) d) e"},
		{"match from inside", "", "a (b #[c|]# d) e", "mm", "a (b c d#[)|]# e"},
		{"no match", "", "a #[b|]# c", "mm", "a #[b|]# c"},
		{"inside brackets", "", "a (b (c) #[d|]#) e", "mi(", "a (#[b (c) d|]#) e"},
		{"closing means the same", "", "a (b #[c|]#) e", "ma)", "a #[(b c)|]# e"},
		{"two out", "", "a (b (#[c|]#) d) e", "2ma(", "a #[(b (c) d)|]# e"},
		{"from a bracket", "", "a #[(|]#b) e", "mi(", "a (#[b|]#) e"},
		{"nearest", "", "a [b (#[c|]#) d] e", "mam", "a [b #[(c)|]# d] e"},
		{"nearest is quoted", "", "(a \"b #[c|]#\" d)", "mim", "(a \"#[b c|]#\" d)"},
		{"quotes by twos", "", `"a" #[b|]# "c"`, `mi"`, `"a" #[b|]# "c"`},
		{"escaped quote", "", `x "a \" #[b|]#" y`, `mi"`, `x "#[a \" b|]#" y`},
		{"over lines", "", "`a\n#[b|]#\nc`", "mi`", "`#[a\nb\nc|]#`"},
		{"not in any", "", "a #[b|]# c", "mi(", "a #[b|]# c"},
		{"word", "", "a fo#[o|]#_bar, c", "miw", "a #[foo_bar|]#, c"},
		{"around word", "", "a f#[o|]#o c", "mawd", "a #[c|]#"},
		{"around last word", "", "a f#[o|]#o\n", "mawd", "a#[\n|]#"},
		{"long word", "", "a f#[o|]#o-bar c", "miW", "a #[foo-bar|]# c"},
		{"paragraph", "", "a\n\nb\n#[c|]#\n\nd\n", "mip", "a\n\n#[b\nc\n|]#\nd\n"},
		{"around paragraph", "", "a\n\nb\n#[c|]#\n\nd\n", "map", "a\n\n#[b\nc\n\n|]#d\n"},
		{"several", "", "(#[a|]#) (#(b|)#)", "ma(d", "#[ |]##(|)#"},
		{"empty brackets", "", "a #[(|]#) c", "mi(d", "a #[)|]# c"},
		{"empty quotes", "", `a #["|]#" c`, `mi"y`, `a #["|]#" c`},
		{"empty function", "go", "package a\nfunc #[f|]#() {}\n", "mif", "package a\nfunc #[f|]#() {}\n"},
		{"one of them empty", "", "f(#[|)]# f(#(b|)#)", "mi(", "f(#[|)]# f(#(b|)#)"},
		{"around empty brackets", "", "a #[(|]#) c", "ma(", "a #[()|]# c"},
		{"unknown language", "", "a #[b|]#", "mif", "a #[b|]#"},
		{"unknown object", "go", "#[a|]#", "miz", "#[a|]#"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTest(t, c.in)
			if c.lang != "" {
				e = newTestIn(t, c.lang, c.in)
			}
			feed(t, e, c.keys)
			if got := shown(e); got != c.want {
				t.Errorf("%s gives\n%s\nwant\n%s", c.keys, got, c.want)
			}
		})
	}
}

// Each half of a split has its own way back from what was expanded.
func TestExpandInSplit(t *testing.T) {
	const in = "package a\nvar z = f(1, g(2, #[y|]#y))\n"
	e := newTestIn(t, "go", in)
	e.Resize(200, 40)
	feed(t, e, "<A-o><A-o><A-o>")
	was := e.view
	feed(t, e, ":vs<ret><A-i><A-i><A-i>2h<A-o><A-o>")
	if e.view == was {
		t.Fatal("it is not split")
	}
	e.focus(was)
	feed(t, e, "<A-i><A-i><A-i>")
	if got := shown(e); got != in {
		t.Errorf("it goes back to %q", got)
	}
}
