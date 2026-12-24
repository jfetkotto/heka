package syntax

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// Blanks take no longer the more of them there are in a row, and what is after them is
// found as before.
func TestBlanksOfWesl(t *testing.T) {
	parse := func(blanks string) string {
		s := "fn f() {" + blanks + "let a = b" + blanks + "<" + blanks + "c; /* d */" + blanks + "/* e */ let g: array<" + blanks + "f32" + blanks + ">" + blanks + "= h; // i\n" + blanks + "/* j */ }"
		tree := Lookup("wesl").Parse(text.New(s), nil, edit.ChangeSet{})
		if tree == nil {
			t.Fatalf("%d blanks give nothing", len(blanks))
		}
		return tree.tree.RootNode().SExpr(tree.gram.lang)
	}
	want := parse(" ")
	if strings.Contains(want, "ERROR") {
		t.Fatal(want)
	}
	began := time.Now()
	for _, blanks := range []string{"  ", "\n", " \t\r\n ", strings.Repeat(" ", 10_000), strings.Repeat("\n ", 5000)} {
		if got := parse(blanks); got != want {
			t.Errorf("with %d blanks there is\n%s, want\n%s", len(blanks), got, want)
		}
	}
	if d := time.Since(began); d > 10*time.Second {
		t.Errorf("it takes %v", d)
	}
}

// After each := in ESDL the scanner looks for the parenthesis that ends a query, and mostly there is
// none. It does not go to the end of a long text for each of them.
func TestQueriesOfESDL(t *testing.T) {
	const n = 8000
	s := "module default {\n" + strings.Repeat("  type A { property b := .c; }\n  alias D := (select E { f := (1) });\n", n) + "}\n"
	began := time.Now()
	tree := Lookup("esdl").Parse(text.New(s), nil, edit.ChangeSet{})
	if tree == nil {
		t.Fatalf("there is no tree after %v", time.Since(began))
	}
	if d := time.Since(began); d > 5*time.Second {
		t.Errorf("it takes %v", d)
	}
	if got := tree.tree.RootNode().SExpr(tree.gram.lang); strings.Contains(got, "ERROR") || strings.Count(got, "(edgeql_fragment)") != n {
		t.Errorf("there are %d queries, want %d, and %d mistakes", strings.Count(got, "(edgeql_fragment)"), n, strings.Count(got, "ERROR"))
	}
}

// Two parentheses that are not closed yet take the parser of TQL too much memory if enough follows.
// What it returns then has nothing in it, and is not taken for the structure of the text.
func TestStoppedParse(t *testing.T) {
	if raceDetector {
		t.Skip("takes too long")
	}
	s := "x = f((\n" + strings.Repeat("total = round(count)\n", 3000)
	if tree := Lookup("tql").Parse(text.New(s), nil, edit.ChangeSet{}); tree != nil && len(tree.Spans(0, len(s))) == 0 {
		t.Error("there is a tree, and nothing in it")
	}
}

// The tables of a grammar are made for the first text in it, and not again for each after that,
// of which there can be many: each block in a Markdown file is one.
func TestTablesMadeOnce(t *testing.T) {
	for _, name := range []string{"sql", "slang", "cython", "vim", "lean"} {
		l, in := Lookup(name), text.New("x\n")
		l.Parse(in, nil, edit.ChangeSet{})
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		l.Parse(in, nil, edit.ChangeSet{})
		runtime.ReadMemStats(&after)
		if n := after.TotalAlloc - before.TotalAlloc; n > 2<<20 {
			t.Errorf("another parse of 2 bytes of %s takes %d KB", name, n>>10)
		}
	}
}

func BenchmarkScanners(b *testing.B) {
	for name, s := range map[string]string{
		"svelte": strings.Repeat("<div><my-one><Two>", 30) + strings.Repeat("<b>x</b>", 3000) + strings.Repeat("</Two></my-one></div>", 30),
		"vue":    "<template>" + strings.Repeat("<div><my-one><Two>", 30) + strings.Repeat("<b>x</b>", 3000) + strings.Repeat("</Two></my-one></div>", 30) + "</template>",
		"wesl":   "fn f() {" + strings.Repeat(" ", 10_000) + "}",
	} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				Lookup(name).Parse(text.New(s), nil, edit.ChangeSet{})
			}
		})
	}
}
