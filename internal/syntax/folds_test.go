package syntax

import (
	"fmt"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

func parseAll(t testing.TB, lang, s string) *Tree {
	t.Helper()
	c, err := edit.NewChangeSet(len(s))
	if err != nil {
		t.Fatal(err)
	}
	tree := Lookup(lang).Parse(text.New(s), nil, c)
	if tree == nil {
		t.Fatalf("%s does not parse", lang)
	}
	return tree
}

func TestFolds(t *testing.T) {
	for _, c := range []struct{ lang, in, want string }{
		{"go", "package a\n\nimport (\n\t\"a\"\n)\n\nconst (\n\tA = 1\n)\n", "3-5 7-9"},
		{"go", "package a\n\n// one\n// two\n\n// three\nvar a = b{\n\t1,\n} // x\n// y\n", "3-4 7-9"},
		{"go", "package a\n\nfunc f(\n\ta int,\n) {\n\tif a {\n\t\tb()\n\t} else {\n\t\tc()\n\t}\n}\n", "3-5 3-11 5-11 6-8 8-10"},
		{"go", "package a\n\nfunc f() {\n\tswitch x {\n\tcase 1:\n\t\ty()\n\tdefault:\n\t\tz()\n\t}\n}\n", "3-10 4-9 5-6 7-8"},
		{"systemverilog", "module m #(\n  parameter A = 1\n) (\n  input logic a\n);\n  always_comb begin\n    case (a)\n      1: b = 1;\n      default: begin\n        c = 1;\n      end\n    endcase\n  end\nendmodule\n",
			"1-3 1-14 3-5 6-13 7-12 9-11"},
		{"systemverilog", "module m;\n  foo #(\n    .A(1)\n  ) u (\n    .a(a)\n  );\n  generate\n    if (A) begin : x\n      assign d = 1;\n    end\n  endgenerate\nendmodule\n", "1-12 2-4 2-6 4-6 7-11 8-10"},
		{"yaml", "a:\n  b: 1\n  c:\n    - d\ne: 2\n", "1-4 3-4"},
		{"toml", "[a]\nb = 1\n\n[c]\nd = [\n  1\n]\n", "1-2 4-7 5-7"},
		{"markdown", "# a\nx\n\n## b\n\n```go\nvar x = y{\n}\n```\n\n# c\n", "1-9 4-9 6-9 7-8"},
		{"python", "def f():\n    if a:\n        b()\n", "1-3 2-3"},
		{"bash", "f() {\n  if a; then\n    b\n  fi\n}\n", "1-5 2-4"},
		{"json", "{\n  \"a\": [\n    1\n  ]\n}\n", "1-5 2-4"},
	} {
		line := func(at int) int { return strings.Count(c.in[:at], "\n") + 1 }
		var got []string
		folds := parseAll(t, c.lang, c.in).Folds(nil)
		slices.SortFunc(folds, func(a, b Fold) int {
			if line(a.From) != line(b.From) {
				return line(a.From) - line(b.From)
			}
			return line(a.To) - line(b.To)
		})
		for _, f := range folds {
			got = append(got, fmt.Sprintf("%d-%d", line(f.From), line(f.To)))
		}
		if s := strings.Join(slices.Compact(got), " "); s != c.want {
			t.Errorf("%s\n%shas %s\nwant %s", c.lang, c.in, s, c.want)
		}
	}
}

func BenchmarkTreeFolds(b *testing.B) {
	tree := parseAll(b, "go", "package a\n"+strings.Repeat("\n// f does.\n// So.\nfunc f() {\n\tif a {\n\t\tb(c, d)\n\t}\n}\n", 5000))
	for b.Loop() {
		if len(tree.Folds(nil)) == 0 {
			b.Fatal("there are none")
		}
	}
}

// However many nodes are in each other, what is asked for at a key takes no call for each, as Go
// ends the process when its stack is full, and no time that goes with their square.
func TestDeepTrees(t *testing.T) {
	stack := debug.SetMaxStack(2 << 20) // for less text to be enough
	t.Cleanup(func() { debug.SetMaxStack(stack) })
	const n = 10_000
	for _, c := range []struct{ lang, start, open, shut string }{
		{"json", "", "[\n", "]"},
		{"javascript", "x = ", "f(\n", ")"},
		{"powershell", "return ", "{\n", "}"},
		{"tcl", "set a ", "[", "]"},
	} {
		s := c.start + strings.Repeat(c.open, n) + strings.Repeat(c.shut, n) + "\n"
		tree, mid := parseAll(t, c.lang, s), len(c.start)+n*len(c.open)
		began := time.Now()
		if got := tree.Brackets(mid-len(c.open), mid+1); len(got) != 2 || got[0].Depth != n-1 || got[1].Depth != n-1 {
			t.Errorf("%s: those in the middle are %v", c.lang, got)
		}
		if folds := len(tree.Folds(nil)); strings.Contains(c.open, "\n") && folds < n {
			t.Errorf("%s has %d folds", c.lang, folds)
		}
		tree.Spans(mid-50, mid+50)
		tree.Objects("function", mid, mid+1)
		if took := time.Since(began); took > 15*time.Second {
			t.Errorf("%s takes %v", c.lang, took)
		}
	}

	// What is nested only for the parser keeps its colours.
	tree := parseAll(t, "javascript", "x = 'a'"+strings.Repeat(" +\n'b'", 3000)+";\n")
	if got := tree.Spans(4, 7); len(got) == 0 || got[0].Scope != "string" {
		t.Errorf("the first part of a long sum is %v", got)
	}
}
