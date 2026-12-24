package syntax

import (
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/text"
)

func TestIndent(t *testing.T) {
	for _, c := range []struct{ lang, in, want string }{
		{"go", "func f() {", "\t"},
		{"go", "\tx := 1", "\t"},
		{"go", "\tif x {", "\t\t"},
		{"go", "\tif x {\n\t} else {", "\t\t"},
		{"go", "\tx(a, b)", "\t"},
		{"go", "\tx(a,", "\t\t"},
		{"go", "\tx(a,\n\t\tb)", "\t"},
		{"go", "func f(a int,\n\tb int) {", "\t"},
		{"go", "\tx(func() {\n\t\ty()\n\t})", "\t"},
		{"go", "\tx(y{", "\t\t"},
		{"go", "\tx(y{\n\t\tz,\n\t})", "\t"},
		{"go", "\tx = \"{\"", "\t"},
		{"go", "\tx = '{' // {", "\t"},
		{"go", "\tx = `\\` + y(", "\t\t"},
		{"go", "\tx /* { */ = 1", "\t"},
		{"go", "\tswitch x {\n\tcase 1:", "\t\t"},
		{"go", "\tswitch x {\n\tcase 1:\n\t\ty()", "\t\t"},
		{"go", "label:", ""},
		{"sv", "module a;", "\t"},
		{"sv", "module a #(", "\t"},
		{"sv", "module a #(\n\tint x\n) (", "\t"},
		{"sv", "module a #(\n\tint x\n) (\n\tinput y\n);", "\t"},
		{"sv", "module a;\n\twire x;", "\t"},
		{"sv", "\tfoo #(\n\t\t.A(1)\n\t) u_foo (", "\t\t"},
		{"sv", "\tfoo #(\n\t\t.A(1)) u_foo (\n\t\t.b(c));", "\t"},
		{"sv", "\talways_ff @(posedge c) begin", "\t\t"},
		{"sv", "\tif (a) begin\n\t\tx = 1;\n\tend else begin", "\t\t"},
		{"sv", "\tif (a) begin\n\t\tx = 1;\n\tend", "\t"},
		{"sv", "\tcase (x)", "\t\t"},
		{"sv", "\tcase (x)\n\t\t2'b00: y = 1;", "\t\t"},
		{"sv", "extern function void f();", ""},
		{"sv", "function void f();", "\t"},
		{"sv", "typedef class c;", ""},
		{"sv", "virtual interface i v;", ""},
		{"sv", "class c;\n\tcovergroup g with function sample(int a);", "\t\t"},
		{"sv", "class c;\n\tcovergroup g with function sample(int a);\n\t\tcoverpoint a;\n\tendgroup\nendclass", ""},
		{"sv", "package p;\n\tinterface class c;\n\t\tint a;\n\tendclass\nendpackage", ""},
		{"sv", "interface i;\n\tdefault clocking cb;\n\tlogic a;\nendinterface", ""},
		{"sv", "\tdefault clocking cb @(posedge clk);", "\t\t"},
		{"sv", "\tdefault clocking cb", "\t\t"},
		{"sv", "interface i;\n\tmodport m (\n\t\tclocking cb,\n\t\tinput r\n\t);\nendinterface", ""},
		{"sv", "module a (\n\tinterface.m b,\n\tinterface c,\n\tinput d\n);\nendmodule", ""},
		{"sv", "module a (interface b);\nendmodule", ""},
		{"sv", "interface a (", "\t"},
		{"sv", "interface a #(int b);", "\t"},
		{"sv", "module m;\n\trandsequence (a)\n\t\ta: b;\n\tendsequence", "\t"},
		{"sv", "virtual class c;", "\t"},
		{"sv", "assert property (x);", ""},
		{"sv", "\tassert (x) else begin", "\t\t"},
		{"sv", "wait fork;", ""},
		{"sv", "logic end_of_it;", ""},
		{"sv", "`begin_keywords", ""},
		{"sv", "endmodule : a", ""},
		{"python", "def f(x):", "\t"},
		{"python", "\tx = 1  # a:", "\t"},
		{"python", "if x:  # a", "\t"},
		{"python", "\tx = f(", "\t\t"},
		{"lua", "if x then", "\t"},
		{"lua", "if x then return end", ""},
		{"lua", "with(function()", "\t"},
		{"lua", "\tif x then\n\t\ty()\n\telseif z then", "\t\t"},
		{"elixir", "def f(x) do", "\t"},
		{"elixir", "def f(x), do: x", ""},
		{"elixir", "\tif x, do: y, else: z", "\t"},
		{"rust", "fn f<'a>(x: &'a str) {", "\t"},
		{"c", "\tx = '{';", "\t"},
		{"yaml", "a:", "\t"},
		{"yaml", "a: 1", ""},
		{"yaml", "- a: 1", "  "},
		{"yaml", "- a:", "  \t"},
		{"yaml", "- a", ""},
		{"bash", "if x; then", "\t"},
		{"bash", "if x; then y; fi", ""},
		{"bash", "if x; then\n\ty\nelse", "\t"},
		{"bash", "for x in a; do", "\t"},
		{"bash", "\techo done", "\t"},
		{"bash", "f() {", "\t"},
		{"bash", "x=${#y}", ""},
		{"tcl", "proc f {a} {", "\t"},
		{"tcl", "button .b -bg #ffffff -command {", "\t"},
		{"tcl", "set a {1 2} ;# as in {", ""},
		{"tcl", "set a {1 2};# as in {", ""},
		{"tcl", "  # as in {", "  "},
		{"tcl", "if {$a} { # as in {", "\t"},
		{"json", "{\"a\": [", "\t"},
		{"markdown", "  - x (y", "  "},
	} {
		doc := text.New(c.in)
		if got := Lookup(c.lang).Indent(doc, doc.Len(), "\t"); got != c.want {
			t.Errorf("%s: after %q it is %q, want %q", c.lang, c.in, got, c.want)
		}
	}
}

func TestCloses(t *testing.T) {
	for _, c := range []struct{ lang, in, want string }{
		{"go", "\tif x {\n\t\ty\n\t\t}", "\t"},
		{"go", "\tx(a,\n\t\tb,\n\t\t)", "\t"},
		{"go", "\tx(y{\n\t\tz,\n\t\t}", "\t"},
		{"go", "\tswitch x {\n\tcase 1:\n\t\ty\n\t\tcase 2:", "\t"},
		{"go", "x }", "none"},
		{"go", "}", "none"},
		{"sv", "\tif (x) begin\n\t\ty;\n\t\tend", "\t"},
		{"sv", "\tif (x) begin\n\t\ty;\n\tend else begin\n\t\tz;\n\t\tend", "\t"},
		{"sv", "module a #(\n\tint x\n) (\n\tinput y\n);\n\twire x;\n\tendmodule", ""},
		{"sv", "\tfoo #(\n\t\t.A(1)\n\t) u (\n\t\t.b(c)\n\t\t)", "\t"},
		{"sv", "\tx = 1; end", "none"},
		{"bash", "if x; then\n\ty\n\tfi", ""},
		{"bash", "if x; then\n\ty\n\telse", ""},
	} {
		doc := text.New(c.in)
		last := c.in[len(c.in)-1]
		got, ok := Lookup(c.lang).Closes(doc, doc.Len(), last >= 'a' && last <= 'z')
		if !ok {
			got = "none"
		}
		if got != c.want {
			t.Errorf("%s: %q gives %q, want %q", c.lang, c.in, got, c.want)
		}
	}
}

// Nothing in a line can make scanning it go wrong.
func FuzzIndent(f *testing.F) {
	for _, s := range samples {
		f.Add(s)
	}
	f.Add("\\")
	f.Add("\"\\")
	f.Fuzz(func(t *testing.T, s string) {
		doc := text.New(strings.ToValidUTF8(s, "?"))
		for _, l := range languages {
			l.Indent(doc, doc.Len(), "  ")
			l.Closes(doc, doc.Len(), true)
			l.Closes(doc, doc.Len(), false)
		}
	})
}
