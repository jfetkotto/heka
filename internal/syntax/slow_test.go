package syntax

import (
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
