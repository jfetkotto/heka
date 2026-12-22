package editor

import (
	"math/rand/v2"
	"strings"
	"testing"
)

func TestAlign(t *testing.T) {
	for _, c := range [][3]string{
		{"a #[=|]# 1\nlong #(=|)# 2\n", "&", "a    #[=|]# 1\nlong #(=|)# 2\n"},
		{"#[a = 1\nlong = 2\nb = 3\n|]#", "s=<ret>&", "a    #[=|]# 1\nlong #(=|)# 2\nb    #(=|)# 3\n"},
		// Columns after each other, of which a line can have fewer.
		{"#[a,b,c\nlong,bb,c\nx,yy\n|]#", "s,<ret>&", "a   #[,|]#b #(,|)#c\nlong#(,|)#bb#(,|)#c\nx   #(,|)#yy\n"},
		{"a #[|<=]# 1\nlong #(|<=)# 2\n", "&", "a    #[|<=]# 1\nlong #(|<=)# 2\n"},
		{"é世 #[=|]#\nabcdef #(=|)#\n", "&", "é世    #[=|]#\nabcdef #(=|)#\n"},
		{"\ta#[=|]#\nabcdefgh#(=|)#\n", "&", "\ta   #[=|]#\nabcdefgh#(=|)#\n"},
		// The tab after the first takes up what was put before it.
		{"a#[=|]#\tx#(=|)#\nabc#(=|)#\tx#(=|)#\n", "&", "a  #[=|]#\tx#(=|)#\nabc#(=|)#\tx#(=|)#\n"},
		{"a#[=|]#\r\nabc#(=|)#\r\n", "&", "a  #[=|]#\r\nabc#(=|)#\r\n"},
		{"a#[=|]#\nabc#(=|)#", "&u", "a#[=|]#\nabc#(=|)#"},
		{"a#[=|]#\nabc#(=|)#\n", "&&", "a  #[=|]#\nabc#(=|)#\n"},
	} {
		e := newTest(t, c[0])
		feed(t, e, c[1])
		if got := shown(e); got != c[2] {
			t.Errorf("%q, %s gives\n%q, want\n%q", c[0], c[1], got, c[2])
		}
	}
	for s, want := range map[string]string{
		"#[a\nb|]#\n":            "several lines",
		"a #[=|]# b #(=|)#\nc\n": "on each of the lines",
		"#[a|]#\n":               "on each of the lines",
	} {
		e := newTest(t, s)
		feed(t, e, "&")
		wantError(t, e, want)
		if got := shown(e); got != s {
			t.Errorf("%q became %q", s, got)
		}
	}
}

// Whatever is aligned, each column of selections is one, and only spaces were added.
func TestAlignRandom(t *testing.T) {
	for seed := range uint64(500) {
		r := rand.New(rand.NewPCG(seed, 2))
		var sb strings.Builder
		for range 2 + r.IntN(5) {
			for range 1 + r.IntN(4) {
				for range r.IntN(6) {
					sb.WriteString([]string{"a", "é", "世", "\t", " "}[r.IntN(5)])
				}
				sb.WriteString("=")
			}
			sb.WriteString("\n")
		}
		e := newTest(t, "#[|]#"+sb.String())
		feed(t, e, "%s=<ret>&")
		d := e.view.doc
		line, n, want := -1, 0, map[int]int{}
		for _, x := range e.view.sel.Ranges() {
			if l := d.text.Line(x.From()); l != line {
				line, n = l, 0
			}
			col := Column(d.text, x.From(), d.TabWidth())
			if w, ok := want[n]; ok && w != col {
				t.Fatalf("seed %d: selection %d of line %d is in column %d, want %d:\n%s", seed, n, line, col, w, d.text)
			}
			want[n] = col
			n++
		}
		if got := strings.ReplaceAll(d.text.String(), " ", ""); got != strings.ReplaceAll(sb.String(), " ", "") {
			t.Fatalf("seed %d: %q became %q", seed, sb.String(), d.text)
		}
	}
}
