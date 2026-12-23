package syntax

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// With its highlights in two parts a language has the same as with all of them at once.
func TestWholeRoots(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	imported := samplesOfImported(t)
	for name, pieces := range map[string][]string{
		"go":    {"// a\n", "// b\n", "\n", "func f() {\n\t// c\n\tvar x = 1\n}\n", "type T int\n", "var v = 2\n", "const c = 3\n", "/* d */", "func g(\n", "import \"x\"\n"},
		"templ": {"// a\n", "\n", "templ f() {\n\t<p>x</p>\n}\n", "func g() {}\n", "type T struct{}\n", imported["templ"]},
		"elm":   {"f x = x\n", "g = let h = 1 in h\n", "-- a\n", "\n", imported["elm"]},
		"gren":  {"f x = x\n", "-- a\n", "\n", imported["gren"]},
	} {
		if wholeRoots[name] == "" {
			t.Errorf("%s is not in two parts", name)
		}
		for range 25 {
			var sb strings.Builder
			if name == "go" || name == "templ" {
				sb.WriteString("package a\n")
			}
			for range r.IntN(40) {
				sb.WriteString(pieces[r.IntN(len(pieces))])
			}
			s := sb.String()
			tree := Lookup(name).Parse(text.New(s), nil, edit.ChangeSet{})
			if tree == nil || len(s) == 0 {
				continue
			}
			g := *tree.gram
			g.near, g.whole = part{}, part{}
			once := &Tree{lang: tree.lang, gram: &g, src: tree.src, tree: tree.tree}
			for range 10 {
				a := r.IntN(len(s))
				b := a + r.IntN(len(s)-a+1)
				if got, want := tree.own(a, b), once.own(a, b); !slices.Equal(got, want) {
					t.Fatalf("%s: from %d to %d of %q:\n%v, want\n%v", name, a, b, s, got, want)
				}
			}
		}
	}
	if len(wholeRoots) != 4 {
		t.Error("one of them is not tried here")
	}
}

// What is drawn in a large file takes no longer than in a small one.
func BenchmarkSpansOfGo(b *testing.B) {
	s := "package a\n" + strings.Repeat("// a\nfunc f() { x() }\n", 20_000)
	tree := Lookup("go").Parse(text.New(s), nil, edit.ChangeSet{})
	for b.Loop() {
		tree.Spans(len(s)/2, len(s)/2+2500)
	}
}
