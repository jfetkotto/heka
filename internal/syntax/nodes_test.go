package syntax

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

func TestObjects(t *testing.T) {
	for _, c := range []struct {
		lang, src, kind string
		around, inside  []string
	}{
		{"go", "package a\nfunc f(a int, b string) { x(1) }\nfunc g() {}\n", "function",
			[]string{"func f(a int, b string) { x(1) }", "func g() {}"}, []string{"x(1)", ""}},
		{"go", "package a\nfunc f(a int, b string) { x(1, y) }\n", "parameter", []string{"a int", "b string", "1", "y"}, nil},
		{"go", "package a\ntype s struct { a int }\ntype i interface { F() }\ntype n int\n", "class",
			[]string{"type s struct { a int }", "type i interface { F() }"}, []string{"a int", "F()"}},
		{"go", "package a\nfunc TestX() { y() }\nfunc z() {}\n", "test", []string{"func TestX() { y() }"}, []string{"y()"}},
		{"sv", "module a (input x, output y);\n  wire z;\nendmodule : a\n", "class",
			[]string{"module a (input x, output y);\n  wire z;\nendmodule : a"}, []string{"wire z;"}},
		{"sv", "module a (input x, output y);\n  b #(.P(1)) u (.c(d), .e);\nendmodule\n", "parameter",
			[]string{"input x", "output y", ".P(1)", ".c(d)", ".e"}, nil},
		{"sv", "module a;\n  b #(.P(1)) u (.c(d), .e);\nendmodule\n", "instance", []string{"b #(.P(1)) u (.c(d), .e);"}, []string{".c(d), .e"}},
		{"sv", "module a;\n  always_comb begin : l\n    x = 1;\n  end\n  initial y = 2;\nendmodule\n", "block",
			[]string{"always_comb begin : l\n    x = 1;\n  end", "begin : l\n    x = 1;\n  end", "initial y = 2;"},
			[]string{"begin : l\n    x = 1;\n  end", "x = 1;", "y = 2;"}},
		{"sv", "class c;\n  function int f(int a);\n    return a;\n  endfunction\n  task t(); #1; endtask\nendclass\n", "function",
			[]string{"function int f(int a);\n    return a;\n  endfunction", "task t(); #1; endtask"}, []string{"return a;", "#1;"}},
		{"json", `{"a": 1, "b": [2, 3]}`, "entry", []string{`"a": 1`, `"b": [2, 3]`, "2", "3"}, nil},
		{"toml", "[a]\nb = 1\n\n[c]\nd = 2\n", "class", []string{"[a]\nb = 1", "[c]\nd = 2"}, nil},
		{"yaml", "a: 1\nb:\n  - c\n", "entry", []string{"a: 1", "b:\n  - c", "- c"}, nil},
		{"bash", "f() { echo a b; }\n", "function", []string{"f() { echo a b; }"}, []string{"echo a b;"}},
		{"tcl", "proc f {a} { puts $a }\n", "function", []string{"proc f {a} { puts $a }"}, []string{"puts $a"}},
		{"markdown", "# a\n\nx\n\n## b\n\ny\n", "class", []string{"# a\n\nx\n\n## b\n\ny", "## b\n\ny"}, nil},
		// Several in one node.
		{"go", "package a\ntype (\n\ta struct{ x int }\n\tb interface{ F() }\n\tc int\n)\n", "class",
			[]string{"type (\n\ta struct{ x int }\n\tb interface{ F() }\n\tc int\n)", "type (\n\ta struct{ x int }\n\tb interface{ F() }\n\tc int\n)"}, []string{"x int", "F()"}},
		{"sv", "module a;\n  b u (.c(d)), v (.e), w ();\nendmodule\n", "instance",
			[]string{"b u (.c(d)), v (.e), w ();", "b u (.c(d)), v (.e), w ();", "b u (.c(d)), v (.e), w ();"}, []string{".c(d)", ".e", ""}},
		{"ruby", "def f(a, b)\nend\n", "parameter", []string{"(a, b)", "(a, b)"}, []string{"a", "b"}},
		// All of what is in one, which can be several nodes.
		{"ruby", "class << a\n  b\n  c\nend\n", "class", []string{"class << a\n  b\n  c\nend"}, []string{"b\n  c"}},
		{"elixir", "defmodule M do\n  def f(a) do\n    x = a\n    x\n  end\n\n  def g(b), do: 1\nend\n", "function",
			[]string{"def f(a) do\n    x = a\n    x\n  end", "def g(b), do: 1"}, []string{"x = a\n    x", "1"}},
		{"clojure", "(comment\n  (a))\n(b)\n; c\n", "comment", []string{"(comment\n  (a))", "; c"}, []string{"(a)", "; c"}},
		{"clojure", "(defn f [a]\n  (g a)\n  (h a))\n", "function", []string{"(defn f [a]\n  (g a)\n  (h a))"}, []string{"[a]\n  (g a)\n  (h a)"}},
		// The last of the parts that a query has each on its own is what it is about.
		{"julia", "function f(a)\n  a\nend\n", "function", []string{"function f(a)\n  a\nend"}, []string{"a"}},
		{"python", "{'a': 1}\n", "entry", []string{"'a': 1"}, []string{"1"}},
	} {
		tree := Lookup(c.lang).Parse(text.New(c.src), nil, edit.ChangeSet{})
		var around, inside []string
		for _, o := range tree.Objects(c.kind, 0, len(c.src)) {
			around = append(around, c.src[o.From:o.To])
			inside = append(inside, c.src[o.InsideFrom:o.InsideTo])
		}
		if !slices.Equal(around, c.around) {
			t.Errorf("%s %s: around is %q, want %q", c.lang, c.kind, around, c.around)
		}
		if c.inside != nil && !slices.Equal(inside, c.inside) {
			t.Errorf("%s %s: inside is %q, want %q", c.lang, c.kind, inside, c.inside)
		}
	}
}

func TestNodes(t *testing.T) {
	src := "package a\n\nfunc f() {\n\tx(1, yy)\n\tz()\n}\n"
	tree := Lookup("go").Parse(text.New(src), nil, edit.ChangeSet{})
	at := func(s string) (int, int) { i := strings.Index(src, s); return i, i + len(s) }

	from, to := at("yy")
	var got []string
	for {
		a, b, ok := tree.Expand(from, to)
		if !ok {
			break
		}
		got = append(got, src[a:b])
		from, to = a, b
	}
	if len(got) < 4 || got[0] != "(1, yy)" || got[1] != "x(1, yy)" || got[len(got)-1] != strings.TrimSpace(src) {
		t.Errorf("expanding gives %q", got)
	}
	from, to = at("(1, yy)")
	if a, b, ok := tree.Shrink(from, to); !ok || src[a:b] != "1" {
		t.Errorf("shrinking gives %q %v", src[a:b], ok)
	}
	from, to = at("1")
	if a, b, ok := tree.Sibling(from, to, false); !ok || src[a:b] != "yy" {
		t.Errorf("next is %q %v", src[a:b], ok)
	}
	from, to = at("yy")
	if a, b, ok := tree.Sibling(from, to, true); !ok || src[a:b] != "1" {
		t.Errorf("previous is %q %v", src[a:b], ok)
	}
	from, _ = at("{")
	if m, ok := tree.Match(from); !ok || src[m] != '}' {
		t.Errorf("the match is at %d, %v", m, ok)
	}
	if _, ok := tree.Match(0); ok {
		t.Error("a word has a match")
	}

	src = "module a;\n  initial begin\n    x = 1;\n  end\nendmodule\n"
	tree = Lookup("sv").Parse(text.New(src), nil, edit.ChangeSet{})
	from, _ = at("begin")
	if m, ok := tree.Match(from); !ok || !strings.HasPrefix(src[m:], "end\n") {
		t.Errorf("begin goes with %d, %v", m, ok)
	}
	end, _ := at("end\n")
	if m, ok := tree.Match(end); !ok || m != from {
		t.Errorf("end goes with %d, %v", m, ok)
	}
}

// It has to be the one that the library finds, which goes through all children for it.
func TestSmallest(t *testing.T) {
	for lang, s := range samples {
		root := Lookup(lang).Parse(text.New(s), nil, edit.ChangeSet{}).tree.RootNode()
		for from := range len(s) + 1 {
			for _, n := range []int{0, 1, 2, 9, 60} {
				a, b := uint32(from), uint32(min(from+n, len(s)))
				if got, want := smallest(root, a, b), root.DescendantForByteRange(a, b); got != want {
					t.Fatalf("%s: from %d to %d it is one from %d to %d, and not from %d to %d", lang, a, b, got.StartByte(), got.EndByte(), want.StartByte(), want.EndByte())
				}
			}
		}
	}
}

// The parser makes up a bracket that is missing. It is in the tree then, but not in the text.
// The words that go together in SystemVerilog are not always in the same node.
func TestMatchWords(t *testing.T) {
	const ends = "end[a-z]*|join[a-z_]*"
	for src, words := range map[string]string{ // the first is the one that ends goes with
		"module m;\n wire a;\nendmodule : m\n":                                                        "module",
		"(* x *) module automatic m (a);\n input a;\nendmodule\n":                                     "module",
		"module m (.*);\nendmodule\n":                                                                 "module",
		"macromodule m;\nendmodule\n":                                                                 "macromodule",
		"interface i (input a);\n virtual interface b c;\nendinterface\n":                             "interface",
		"program p;\n wire a;\nendprogram\n":                                                          "program",
		"package p;\n typedef class c;\nendpackage\n":                                                 "package",
		"checker c;\nendchecker\n":                                                                    "checker",
		"interface class c;\n pure virtual function void f();\nendclass\n":                            "class",
		"class c;\n extern function void f();\n extern task t();\nendclass\n":                         "class",
		"function automatic int f(int a);\n return a;\nendfunction\n":                                 "function",
		"function c::new(int a);\n super.new(a);\nendfunction\n":                                      "function",
		"task t;\n input a;\n a = 1;\nendtask : t\n":                                                  "task",
		"primitive p (o, a);\n output o;\n input a;\n table 0 : 0; endtable\nendprimitive\n":          "primitive table",
		"config c;\n design top;\nendconfig\n":                                                        "config",
		"module m;\n generate case (P) 1: wire x; endcase endgenerate\nendmodule\n":                   "module generate case",
		"module m;\n clocking c @(posedge a); input b; endclocking\nendmodule\n":                      "module clocking",
		"module m;\n property p; a |-> b; endproperty\n assert property (p);\nendmodule\n":            "module property",
		"module m;\n sequence s; a ##1 b; endsequence\nendmodule\n":                                   "module sequence",
		"module m;\n covergroup g; coverpoint x; endgroup\nendmodule\n":                               "module covergroup",
		"module m;\n specify (a => b) = 1; endspecify\nendmodule\n":                                   "module specify",
		"module m;\n initial begin unique case (x) 1: y = 1; endcase end\nendmodule\n":                "module begin case",
		"module m;\n initial begin casez (x) 1: casex (y) 1: z = 1; endcase endcase end\nendmodule\n": "module begin casez casex",
		"module m;\n initial begin randcase 1: a = 1; endcase end\nendmodule\n":                       "module begin randcase",
		"module m;\n initial fork a = 1; fork b = 1; join_none join_any\nendmodule\n":                 "module fork fork",
		"module m;\n initial fork a = 1; join\nendmodule\n":                                           "module fork",
	} {
		tree := Lookup("sv").Parse(text.New(src), nil, edit.ChangeSet{})
		// The words are in the order of their ends from the last one on, as each is in the one before.
		var opens []int
		at := 0
		for _, w := range strings.Fields(words) {
			m := regexp.MustCompile(`\b` + w + `\b`).FindStringIndex(src[at:])
			opens = append(opens, at+m[0])
			at += m[1]
		}
		closes := regexp.MustCompile(`\b(`+ends+`)\b`).FindAllStringIndex(src, -1)
		if len(closes) != len(opens) {
			t.Fatalf("%d words of %q have an end, and %d are given", len(closes), src, len(opens))
		}
		for i, open := range opens {
			shut := closes[len(closes)-1-i][0]
			if to, ok := tree.Match(open); !ok || to != shut {
				t.Errorf("%q goes with %q (%v), want %q", src[open:], src[to:], ok, src[shut:])
			}
			if to, ok := tree.Match(shut); !ok || to != open {
				t.Errorf("%q goes with %q (%v), want %q", src[shut:], src[to:], ok, src[open:])
			}
		}
		// Anything else that looks like one has none.
		for _, m := range regexp.MustCompile(`\b(interface|function|task|class|property)\b`).FindAllStringIndex(src, -1) {
			if to, ok := tree.Match(m[0]); ok && !slices.Contains(opens, m[0]) {
				t.Errorf("%q goes with %q", src[m[0]:], src[to:])
			}
		}
	}
}

func TestMatchMissing(t *testing.T) {
	for _, c := range []struct{ lang, src string }{
		{"go", "package a\n\nfunc f() {\n\tg(1, (2)\n}\n"},
		{"go", "package a\n\nfunc f() {\n\tif x {\n\t\ty()\n}\n\nvar z = 1\n"},
		{"json", "{\"a\": [1, 2, {\"b\": 3}\n"},
		{"sv", "module m;\n  assign a = (b + (c);\nendmodule\n"},
	} {
		tree := Lookup(c.lang).Parse(text.New(c.src), nil, edit.ChangeSet{})
		for at := range c.src {
			i := strings.IndexByte("([{", c.src[at])
			if to, ok := tree.Match(at); i >= 0 && ok && c.src[to] != ")]}"[i] {
				t.Errorf("%s: %q goes with %q, in %q", c.lang, c.src[at:], c.src[to:], c.src)
			}
		}
	}
}

// Many queries have the comma as a part of the item before it, which is then not all there is.
func TestObjectsWithCommas(t *testing.T) {
	for lang, src := range map[string]string{
		"py": "f(aa, bb=1, cc)\n", "c": "int f(int aa, char *bb, int cc);\n", "rust": "fn f(aa: u8, bb: u8, cc: u8) {}\n", "js": "f(aa, [1], cc);\n", "go": "package a\n\nfunc f(aa int, bb int, cc int) {}\n",
	} {
		tree := Lookup(lang).Parse(text.New(src), nil, edit.ChangeSet{})
		var got []string
		for _, o := range tree.Objects("parameter", 0, len(src)) {
			if o.From != o.InsideFrom || o.To != o.InsideTo {
				t.Errorf("%s: %q has %q inside", lang, src[o.From:o.To], src[o.InsideFrom:o.InsideTo])
			}
			got = append(got, src[o.From:o.To])
		}
		in := src[strings.LastIndex(src[:strings.Index(src, "aa")], "(")+1 : strings.LastIndex(src, ")")]
		if want := strings.Split(in, ", "); !slices.Equal(got, want) {
			t.Errorf("%s has %q, want %q", lang, got, want)
		}
	}
}
