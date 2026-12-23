package editor

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/text"
)

func TestTypeIndented(t *testing.T) {
	for _, c := range []struct{ name, lang, in, keys, want string }{
		{"go block", "go", "func f() #[|]#", "i{<ret>if x {<ret>y()<ret>}<ret>}", "func f() {\n\tif x {\n\t\ty()\n\t}\n}#[|]#"},
		{"go cases", "go", "func f() {\n\tswitch x {#[|]#\n\t}\n}", "i<ret>case 1:<ret>y()<ret>default:<ret>z()",
			"func f() {\n\tswitch x {\n\tcase 1:\n\t\ty()\n\tdefault:\n\t\tz()#[|]#\n\t}\n}"},
		{"between brackets", "go", "\tx({#[|]#})", "i<ret>", "\tx({\n\t\t#[|]#\n\t})"},
		{"between brackets in text", "", "x{#[|]#}", "i<ret>", "x{\n\t#[|]#\n}"},
		{"sv", "sv", "#[|]#", "imodule a;<ret>always_comb begin<ret>x = 1;<ret>end<ret>endmodule<esc>",
			"module a;\n\talways_comb begin\n\t\tx = 1;\n\tend\nendmodule#[|]#"},
		{"sv label", "sv", "module a;\n\tinitial begin#[|]#", "i<ret>x;<ret>end : b", "module a;\n\tinitial begin\n\t\tx;\n\tend : b#[|]#"},
		{"not yet a word", "sv", "begin#[|]#", "i<ret>end_x", "begin\n\tend_x#[|]#"},
		{"old text stays", "sv", "begin\n\t\ten#[d|]#\n", "a<esc>", "begin\n\t\ten#[d|]#\n"},
		{"several cursors", "sv", "begin\n\t#[|]#\nend\nbegin\n\t#(|)#\nend\n", "iif (x) begin<ret>y;<ret>end<ret>z;",
			"begin\n\tif (x) begin\n\t\ty;\n\tend\n\tz;#[|]#\nend\nbegin\n\tif (x) begin\n\t\ty;\n\tend\n\tz;#(|)#\nend\n"},
		{"open below", "go", "func f() #[{|]#\n}\n", "ox", "func f() {\n\tx#[|]#\n}\n"},
		{"open below empty", "go", "func f() {\n\tx\n#[\n|]#}\n", "oy", "func f() {\n\tx\n\n\ty#[|]#\n}\n"},
		{"open above closing", "go", "func f() {\n#[}|]#\n", "Ox", "func f() {\n\tx#[|]#\n}\n"},
		{"open above", "go", "func f() {\n\t#[x|]#\n}\n", "Oy", "func f() {\n\ty#[|]#\n\tx\n}\n"},
		{"undone at once", "sv", "begin#[|]#", "i<ret>x;<ret>end<ret><esc>u", "begin#[|]#"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTest(t, c.in)
			if c.lang != "" {
				e = newTestIn(t, c.lang, c.in)
			}
			e.view.doc.indent = "\t"
			feed(t, e, c.keys)
			if got := shown(e); got != c.want {
				t.Errorf("%s gives\n%s\nwant\n%s", c.keys, got, c.want)
			}
		})
	}
}

// It has to be the line that is found by looking at each before it in turn.
func TestLastInk(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	for range 200 {
		rope := text.New(pieces(r, r.IntN(15), " ", "\t", "\n", "\r\n", strings.Repeat("\n", 700), "x", "é"))
		for range 5 {
			line := r.IntN(rope.Lines())
			want := line
			for want > 0 && blank(rope, want) {
				want--
			}
			if got := rope.Line(lastInk(rope, rope.LineEnd(line))); got != want {
				t.Fatalf("before line %d the last text is in %d, want %d in %q", line, got, want, rope)
			}
		}
	}
}
