package editor

import (
	"fmt"
	"testing"
)

func TestBracketsInText(t *testing.T) {
	for _, c := range [][3]string{
		{"go", "package a\n\nfunc f() { g(\"(\") } // (\n", "[{17 0} {18 0} {20 0} {23 1} {27 1} {29 0}]"},
		{"rust", "/// a (b)\nfn f() { g![(1)]; }\n", "[{14 0} {15 0} {17 0} {21 1} {22 2} {24 2} {25 1} {28 0}]"},
	} {
		d := newTestIn(t, c[0], "#[|]#"+c[1]).view.doc
		d.structure()
		n := d.text.Len()
		if got := fmt.Sprint(d.Brackets(d.Highlights(0, n), 0, n)); got != c[2] {
			t.Errorf("%s: %q has %s, want %s", c[0], c[1], got, c[2])
		}
	}
	// Until the text is parsed again they are where they went to.
	e := newTestIn(t, "go", "#[p|]#ackage a\n\nvar x = (1)\n")
	d := e.view.doc
	d.structure()
	feed(t, e, "O// (<esc>")
	n := d.text.Len()
	if got := fmt.Sprint(d.Brackets(d.Highlights(0, n), 0, n)); got != "[{24 0} {26 0}]" {
		t.Errorf("there is %s in %q", got, d.text)
	}
}
