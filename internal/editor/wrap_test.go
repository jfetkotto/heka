package editor

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/text"
)

// Every row fits, none is empty, and all of them are the line.
func TestWrapLine(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for range 400 {
		tab := []int{2, 3, 4, 8}[r.IntN(4)]
		s := pieces(r, 60, "word ", "a", "longer_name", "\t", "漢", "e\u0301", "  ", "(x, y)")
		line, width := text.New("one\n"+s+"\ntwo"), 10+r.IntN(30)
		start := line.LineStart(1)
		var hints []InlayHint
		for at := start; at < line.LineEnd(1); at = line.NextGrapheme(at) {
			if r.IntN(9) == 0 {
				hints = append(hints, InlayHint{At: at, Width: 1 + r.IntN(8)})
			}
		}
		rows := wrapLine(line, 1, width, tab, hints)
		shownAt := func(off int, with bool) int { // with those at off itself
			n := Column(line, off, tab)
			for _, h := range hints {
				if h.At < off || with && h.At == off {
					n += h.Width
				}
			}
			return n
		}
		if rows[0] != (rowStart{at: start}) {
			t.Fatalf("the first row starts at %+v", rows[0])
		}
		for i, a := range rows {
			if a.col != Column(line, a.at, tab) || a.shift != shownAt(a.at, false)-a.col || a.shown != shownAt(a.at, false) && a.shown != shownAt(a.at, true) {
				t.Fatalf("%+v is not where that is in %q", a, s)
			}
			if i == 0 {
				continue
			}
			if b := rows[i-1]; a.shown <= b.shown || a.shown-b.shown > width {
				t.Fatalf("a row of %d columns, for %d: %q", a.shown-b.shown, width, s)
			}
		}
		if last := rows[len(rows)-1]; shownAt(line.LineEnd(1), true)+1-last.shown > width {
			t.Fatalf("the last row is too long: %q", s)
		}
	}
}

func wrapping(t *testing.T, s string) *Editor {
	e := newTest(t, s)
	e.options.SoftWrap = true
	e.Resize(25, 8) // with five columns for line numbers
	return e
}

func TestMoveInWrapped(t *testing.T) {
	const s = "one\n#[a|]#aaa bbbb cccc dddd eeee ffff gggg hhhh\ntwo\nthree\n"
	for _, c := range []struct{ keys, want string }{
		{"", "2:1 row 1"},
		{"j", "2:21 row 2"},
		{"jj", "3:1 row 3"},
		{"jjj", "4:1 row 4"},
		{"jjjkk", "2:21 row 2"},
		{"1j", "3:1 row 3"}, // with a count by lines
		{"2j", "4:1 row 4"},
		{"lllj", "2:24 row 2"},
		{"llljjj", "4:4 row 4"}, // "two" is too short, which does not matter after it
		{"gl", "2:39 row 2"},
		{"i<down><esc>", "2:21 row 2"},
	} {
		e := wrapping(t, s)
		e.Resize(25, 20)
		feed(t, e, c.keys)
		at := e.cursor(e.view)
		row, _ := e.view.at(at)
		if got := fmt.Sprintf("%d:%d row %d", e.view.doc.text.Line(at)+1, Column(e.view.doc.text, at, tabWidth)+1, row); got != c.want {
			t.Errorf("%q: at %s, want %s", c.keys, got, c.want)
		}
	}
}

// Whatever one does, the cursor stays in sight, and the rows are those of the text.
func TestScrollWrapped(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	e := wrapping(t, "#[x|]#"+pieces(r, 1500, "word ", "漢字 ", "\t", "\n", "a_long_name_that_is_cut_somewhere ", "x")+"\n")
	keys := []string{"j", "k", "J", "<C-d>", "<C-u>", "<C-f>", "<C-b>", "zj", "zk", "zz", "zt", "zb", "ge", "gg", "gl", "gh", "w", "5j", "iab <esc>", "u", "gt", "gb", "xd", "x"}
	for range 1500 {
		k := keys[r.IntN(len(keys))]
		feed(t, e, k)
		v := e.view
		if row, x := v.at(e.cursor(v)); row < 0 || row >= v.height || x < 0 || x >= v.width {
			t.Fatalf("after %q the cursor is in row %d, column %d", k, row, x)
		}
		rows := v.TextRows(v.height)
		for i, row := range rows {
			if i > 0 && row.At != rows[i-1].End {
				t.Fatalf("after %q row %d starts at %d, and the one before ends at %d", k, i, row.At, rows[i-1].End)
			}
			if v.LineAt(i) != row.Line {
				t.Fatalf("row %d has line %d, not %d", i, v.LineAt(i), row.Line)
			}
			if row.First && v.RowOf(row.Line) != i {
				t.Fatalf("line %d is in row %d, not %d", row.Line, v.RowOf(row.Line), i)
			}
		}
	}
}

func TestFoldInWrapped(t *testing.T) {
	long := strings.Repeat("word ", 8)
	e := wrapping(t, "#[a|]# "+long+"{{{\nb\nc }}}\nd "+long+"\n")
	e.options.Folding.Markers, e.options.Folding.Marker = true, [2]string{"{{{", "}}}"}
	feed(t, e, "zc")
	if e.view.Hidden(0) != 2 {
		t.Fatalf("%d lines are hidden", e.view.Hidden(0))
	}
	n := len(e.view.rowsOf(0))
	for range n {
		feed(t, e, "j")
	}
	if line := e.view.doc.text.Line(e.cursor(e.view)); line != 3 {
		t.Errorf("at line %d after the fold", line+1)
	}
	feed(t, e, "k")
	if p := e.view.placeOf(e.cursor(e.view)); p != (rowPlace{0, n - 1}) {
		t.Errorf("at %+v, want the last row of the fold", p)
	}
}

func TestToggleSoftWrap(t *testing.T) {
	e := newTest(t, "#[x|]# "+strings.Repeat("word ", 90)+"\nnext\n")
	feed(t, e, ":toggle-soft-wrap<ret>gl")
	if rows := e.view.TextRows(20); len(rows) < 6 || e.view.Left() != 0 {
		t.Errorf("%d rows, from column %d", len(rows), e.view.Left())
	}
	feed(t, e, ":toggle-soft-wrap<ret>")
	if rows := e.view.TextRows(20); len(rows) != 3 || e.view.Left() == 0 {
		t.Errorf("%d rows, from column %d", len(rows), e.view.Left())
	}
}

func TestLabelsInWrapped(t *testing.T) {
	e := wrapping(t, "#[x|]# some words a_name_that_is_longer_than_a_row_has_room after it\n")
	feed(t, e, "gw")
	var got []string
	for _, l := range e.Labels() {
		got = append(got, fmt.Sprintf("%s %d,%d", e.view.doc.text.Text(l.word.From(), l.word.To()), l.Row, l.X))
	}
	want := "some 0,2; words 0,7; a_name_that_is_longer_than_a_row_has_room 1,0; after 3,4; it 3,10"
	if s := strings.Join(got, "; "); s != want {
		t.Errorf("got  %s\nwant %s", s, want)
	}
}
