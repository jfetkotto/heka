package editor

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/edit"
)

func TestMoveLines(t *testing.T) {
	for _, c := range [][3]string{
		{"#[a|]#\nb\nc\n", "<A-j>", "b\n#[a|]#\nc\n"},
		{"#[a|]#\nb\nc\n", "2<A-j>", "b\nc\n#[a|]#\n"},
		{"#[a|]#\nb\nc\n", "9<A-j>", "b\nc\n#[a|]#\n"},
		{"a\nb\n#[c|]#\n", "<A-k>", "a\n#[c|]#\nb\n"},
		{"a\n#[b\nc|]#\nd\n", "<A-k>", "#[b\nc|]#\na\nd\n"},
		{"a\n#[|b\nc]#\nd\n", "<A-j>", "a\nd\n#[|b\nc]#\n"},
		{"#[a|]#\nb\n#(c|)#\nd\n", "<A-j>", "b\n#[a|]#\nd\n#(c|)#\n"},
		{"#[a|]#\n#(b|)#\nc\n", "<A-j>", "c\n#[a|]#\n#(b|)#\n"},
		{"#[a|]#\nb\n#(c|)#\n", "<A-j>", "b\n#[a|]#\n#(c|)#\n"}, // one of them cannot
		{"#[a|]#\nb\n#(c|)#\n", "2<A-j>", "b\n#[a|]#\n#(c|)#\n"},
		{"#[a|]#\nb", "<A-j>", "b\n#[a|]#"}, // no line ending at the end, nor afterwards
		{"a\n#[b|]#", "<A-k>", "#[b|]#\na"},
		{"a\r\n#[b|]#\r\n", "<A-k>", "#[b|]#\r\na\r\n"},
		{"a\n\n#[b|]#\n", "<A-k>", "a\n#[b|]#\n\n"},
		{"#[a|]#\nb\nc\n", "<A-j>u", "#[a|]#\nb\nc\n"},
		{"#[a|]#\nb\nc\n", "2<A-j>u", "#[a|]#\nb\nc\n"},
		{"#[a|]#\nb\nc\n", "<A-j>.", "b\nc\n#[a|]#\n"},
		{"#[a|]#\n", "<A-j>", "#[a|]#\n"},
	} {
		e := newTest(t, c[0])
		feed(t, e, c[1])
		if got := shown(e); got != c[2] {
			t.Errorf("%q, %s gives\n%q, want\n%q", c[0], c[1], got, c[2])
		}
	}
	e := newTest(t, "a\n#[b|]#\n")
	feed(t, e, "<A-j>")
	wantStatus(t, e, "this is the last line")
	feed(t, e, "<A-k><A-k>")
	wantStatus(t, e, "this is the first line")
}

// Any lines move as they do in a list of them, and undo brings all back.
func TestMoveRandomLines(t *testing.T) {
	for seed := range uint64(1500) {
		r := rand.New(rand.NewPCG(seed, 1))
		var list []string
		for i := range 1 + r.IntN(9) {
			list = append(list, strings.Repeat(string(rune('a'+i)), r.IntN(4)))
		}
		s := strings.Join(list, "\n")
		ended := r.IntN(2) == 0
		if ended {
			s += "\n"
		}
		if s == "" || !ended && list[len(list)-1] == "" {
			continue // the last line is then none to move
		}
		e := newTest(t, "#[|]#"+s)
		text := e.view.doc.text
		marked := make([]bool, len(list))
		var ranges []edit.Range
		for i := range list {
			if r.IntN(3) == 0 || i == 0 && len(ranges) == 0 && r.IntN(2) == 0 || i == len(list)-1 && len(ranges) == 0 {
				marked[i] = true
				at := text.LineStart(i)
				ranges = append(ranges, edit.Point(at).Block(text))
			}
		}
		e.setSelection(e.view, edit.Select(r.IntN(len(ranges)), ranges...))
		down, want := r.IntN(2) == 0, slices.Clone(list)
		order := make([]int, len(list))
		for i := range order {
			order[i] = i
			if down {
				order[i] = len(list) - 1 - i
			}
		}
		step := map[bool]int{true: 1, false: -1}[down]
		for _, i := range order {
			if to := i + step; marked[i] && to >= 0 && to < len(list) && !marked[to] {
				want[i], want[to] = want[to], want[i]
				marked[i], marked[to] = false, true
			}
		}
		feed(t, e, map[bool]string{true: "<A-j>", false: "<A-k>"}[down])
		joined := strings.Join(want, "\n")
		if ended {
			joined += "\n"
		}
		now := e.view.doc.text
		if now.String() != joined {
			t.Fatalf("seed %d, down %v: %q gives %q, want %q", seed, down, s, now, joined)
		}
		on := make([]bool, len(list))
		for _, x := range e.view.sel.Ranges() {
			on[min(now.Line(x.From()), len(on)-1)] = true
		}
		if !slices.Equal(on, marked) {
			t.Fatalf("seed %d, down %v: %q has %v selected in %q, want %v", seed, down, s, on, now, marked)
		}
		feed(t, e, "u")
		if got := e.view.doc.text.String(); got != s && joined != s {
			t.Fatalf("seed %d: undo gives %q, want %q", seed, got, s)
		}
	}
}

func TestMoveFolds(t *testing.T) {
	const src = "x\n// {{{\nb\n// }}}\ny\n"
	e := foldTest(t, "a.go", src)
	feed(t, e, "jzc<A-k>")
	wantDoc(t, e, "// {{{\nb\n// }}}\nx\ny\n")
	if e.view.Hidden(0) == 0 {
		t.Error("the fold that moved is open")
	}
	feed(t, e, "j<A-k>") // past it, as a whole
	wantDoc(t, e, "x\n// {{{\nb\n// }}}\ny\n")
	if e.view.Hidden(1) == 0 {
		t.Error("the fold that was passed is open")
	}
	feed(t, e, "<A-j>")
	wantDoc(t, e, "// {{{\nb\n// }}}\nx\ny\n")
	if e.view.Hidden(0) == 0 {
		t.Error("the fold that was passed is open")
	}
}

func TestSwapItems(t *testing.T) {
	for _, c := range [][4]string{
		{"go", "f(#[a|]#, b, c)", "<A-l>", "f(b, #[a|]#, c)"},
		{"go", "f(#[a|]#, b, c)", "2<A-l>", "f(b, c, #[a|]#)"},
		{"go", "f(#[a|]#, b, c)", "9<A-l>", "f(b, c, #[a|]#)"},
		{"go", "f(#[a|]#, b, c)", "<A-l>u", "f(#[a|]#, b, c)"},
		{"go", "f(#[a|]#, a, c)", "<A-l><A-l>", "f(a, c, #[a|]#)"},
		{"go", "f(#[a|]#, b, c)", "<A-l>.", "f(b, c, #[a|]#)"},
		{"go", "f(a, g(x, y), l#[o|]#ng)", "<A-h>", "f(a, l#[o|]#ng, g(x, y))"},
		{"go", "f(#[a|]#, g(x, y), long)", "<A-l>", "f(g(x, y), #[a|]#, long)"},
		{"go", "f(a, g(#[x|]#, y), long)", "<A-l>", "f(a, g(y, #[x|]#), long)"},
		{"go", "f(#[a|]#, b)\nf(#(c|)#, d)", "<A-l>", "f(b, #[a|]#)\nf(d, #(c|)#)"},
		{"go", "func f(#[a|]# int, b string) {}", "<A-l>", "func f(b string, #[a|]# int) {}"},
		{"go", "var x = []int{1, #[2|]#2, 3}", "<A-h>", "var x = []int{#[2|]#2, 1, 3}"},
		{"py", "def f(a, #[b|]#=1):\n  pass", "<A-h>", "def f(#[b|]#=1, a):\n  pass"},
		{"c", "int f(int #[a|]#, char *b);", "<A-l>", "int f(char *b, int #[a|]#);"},
		{"sv", "module m (\n  input #[c|]#lk, // the clock\n  input rst_n // low\n);\nendmodule", "<A-l>",
			"module m (\n  input rst_n, // low\n  input #[c|]#lk // the clock\n);\nendmodule"},
		{"sv", "module m (\n  input clk, // the clock\n  input #[r|]#st\n);\nendmodule", "<A-h>",
			"module m (\n  input #[r|]#st,\n  input clk // the clock\n);\nendmodule"},
		{"sv", "module m;\n  b u (.#[x|]#(y), .z(1));\nendmodule", "<A-l>", "module m;\n  b u (.z(1), .#[x|]#(y));\nendmodule"},
		{"sv", "module m;\n  b # (.P(1), .#[Q|]#(2)) u ();\nendmodule", "<A-h>", "module m;\n  b # (.#[Q|]#(2), .P(1)) u ();\nendmodule"},
	} {
		e := newTestIn(t, c[0], c[1]+"\n")
		feed(t, e, c[2])
		if got := shown(e); got != c[3]+"\n" {
			m, _ := e.Status()
			t.Errorf("%s: %s gives\n%s\nwant\n%s\n(%s)", c[1], c[2], got, c[3], m)
		}
	}
	for _, c := range [][4]string{
		{"go", "f(#[a|]#, b)", "<A-h>", "first in its list"},
		{"go", "f(#[a|]#)", "<A-l>", "last in its list"},
		{"go", "f(#[a|]#)\ng(b)", "<A-l>", "last in its list"},
		{"go", "#[v|]#ar x int", "<A-l>", "no argument"},
		{"sv", "module m (input logic #[a|]#, b);\nendmodule", "<A-l>", "takes its type"},
		{"sv", "module m (\n  input #[a|]#,\n`ifdef X\n  input b,\n`endif\n  input c\n);\nendmodule", "<A-l>", ""},
	} {
		e := newTestIn(t, c[0], c[1]+"\n")
		feed(t, e, c[2])
		if got := shown(e); got != c[1]+"\n" {
			t.Errorf("%s: %s gives %s", c[1], c[2], got)
		}
		wantError(t, e, c[3])
	}
}
