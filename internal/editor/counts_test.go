package editor

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// copyOneByOne is what a count of C has to do: the same as so many without one.
func copyOneByOne(e *Editor, step, n int) edit.Selection {
	was := e.view.sel
	for range n {
		e.copySelection(step)
	}
	out := e.view.sel
	e.setSelection(e.view, was)
	return out
}

func TestCopySelectionCount(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 400 {
		s := pieces(r, 60, "ab", "\t", "漢", " ", "\n", "\n", "e\u0301", "abcdef", "\r\n")
		e := newTest(t, "#[x|]#")
		e.view.doc.text = text.New(s)
		var ranges []edit.Range
		for range 1 + r.IntN(3) {
			at := r.IntN(len(s))
			ranges = append(ranges, edit.Range{Anchor: at, Head: min(at+r.IntN(4), len(s))}.Block(e.view.doc.text))
		}
		e.setSelection(e.view, edit.Select(r.IntN(len(ranges)), ranges...))
		was, n, step := e.view.sel, 1+r.IntN(8), 1-2*r.IntN(2)
		want := copyOneByOne(e, step, n)
		e.count = n
		e.copySelection(step)
		e.count = 0
		if got := e.view.sel; !got.Equal(want) {
			t.Fatalf("%d times %d from %v in %q: %v, want %v", n, step, was, s, got, want)
		}
	}
}

// A count goes as far as there is something to do.
func TestLargeCounts(t *testing.T) {
	lines := strings.Repeat("a b\n", 20_000)
	began := time.Now()
	for _, c := range []struct{ in, keys string }{
		{"#[a|]# b\n" + lines, "1000000C"},
		{"#[a|]# b a b", "/b<ret>1000000n"},
		{"#[a|]# b a b", "/b<ret>v1000000n"},
	} {
		feed(t, newTest(t, c.in), c.keys)
	}
	e := newTestIn(t, "go", "package a\nvar z = f(#[1|]#, 2, 3)\n")
	feed(t, e, "1000000<A-n>")
	if got := shown(e); got != "package a\nvar z = f(1, 2, #[3|]#)\n" {
		t.Errorf("the last is not selected: %q", got)
	}
	feed(t, e, "1000000<A-i>")
	if took := time.Since(began); took > 10*time.Second {
		t.Errorf("it takes %v", took)
	}

	// Going round ends where it would.
	for n := 1; n < 40; n++ {
		one, all := newTest(t, "#[x|]# a a a a a"), newTest(t, "#[x|]# a a a a a")
		feed(t, one, "/a<ret>"+strings.Repeat("n", n))
		feed(t, all, "/a<ret>"+strconv.Itoa(n)+"n")
		if a, b := shown(one), shown(all); a != b {
			t.Errorf("%dn gives %q, want %q", n, b, a)
		}
	}

	// What cannot be taken back in time is not begun.
	e = newTest(t, "#["+strings.Repeat("x", 1000)+"|]#")
	was := e.view.doc.text.Len()
	feed(t, e, "y")
	for _, keys := range []string{"1000000p", "1000000P"} {
		feed(t, e, keys)
		wantError(t, e, "is too much")
	}
	if n := e.view.doc.text.Len(); n != was {
		t.Errorf("there are %d bytes", n)
	}
	e = newTest(t, "#["+strings.Repeat("x\n", 100)+"|]#")
	for _, keys := range []string{"1000000>"} {
		feed(t, e, keys)
		wantError(t, e, "is too much")
	}
	feed(t, e, "3>")
	if got := e.view.doc.text.LineEnd(0); got != 3*len(e.view.doc.indent)+1 {
		t.Errorf("the first line has %d bytes", got)
	}
}

func BenchmarkCopySelection(b *testing.B) {
	e := newTest(b, "#[a|]# b\n"+strings.Repeat("a b\n", 3000))
	was := e.view.sel
	for b.Loop() {
		e.setSelection(e.view, was)
		e.count = 3000
		e.copySelection(1)
	}
	if n := len(slices.Clone(e.view.sel.Ranges())); n < 3000 {
		b.Fatal(n)
	}
}
