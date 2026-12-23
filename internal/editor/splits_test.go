package editor

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// checkViews fails if the views do not fill the screen without overlapping,
// but for the lines between them, or have a selection outside their text.
func checkViews(t *testing.T, e *Editor) {
	t.Helper()
	cells := 0
	seen := map[[2]int]bool{}
	focused := false
	e.places(func(p *place) {
		if p.doc != nil && p.at.To() > p.doc.text.Len() {
			t.Fatalf("a place is at %v of %d bytes", p.at, p.doc.text.Len())
		}
	})
	for _, v := range e.views {
		focused = focused || v == e.view
		for x := v.X; x < v.X+v.W; x++ {
			for y := v.Y; y < v.Y+v.H; y++ {
				if x >= e.w || y >= e.h || seen[[2]int{x, y}] {
					t.Fatalf("views overlap or are off the screen at %d,%d", x, y)
				}
				seen[[2]int{x, y}] = true
				cells++
			}
		}
		n, last := v.doc.text.Len(), -1
		for _, r := range v.sel.Ranges() {
			if r.From() < last || r.To() > n {
				t.Fatalf("ranges %v in %d bytes", v.sel.Ranges(), n)
			}
			last = r.To()
		}
		if v.top < 0 || v.top >= v.doc.text.Lines() {
			t.Fatalf("top is %d of %d lines", v.top, v.doc.text.Lines())
		}
	}
	if !focused {
		t.Fatal("the view keys go to is not on the screen")
	}
	if len(e.views) == 1 && cells != e.w*e.h {
		t.Fatalf("one view has %d cells of %d", cells, e.w*e.h)
	}
}

func TestSplits(t *testing.T) {
	e := newTest(t, "#[o|]#ne\ntwo\nthree\n")
	e.Resize(81, 20)
	index := func(want int) {
		t.Helper()
		checkViews(t, e)
		for i, v := range e.views {
			if v == e.view && i != want {
				t.Errorf("in view %d, want %d", i, want)
			}
		}
	}
	// 0 | 1
	//   |---
	//   | 2
	feed(t, e, "<C-w>v<C-w>s")
	if len(e.views) != 3 {
		t.Fatalf("%d views", len(e.views))
	}
	index(2)
	if a, b := e.views[0], e.views[1]; a.W != 40 || b.X != 41 || b.W != 40 || b.H != 10 {
		t.Errorf("places are %+v and %+v", a, b)
	}
	feed(t, e, "<C-w>k")
	index(1)
	feed(t, e, "<C-w>k")
	index(1)
	feed(t, e, "<C-w>h")
	index(0)
	feed(t, e, "<C-w>l")
	index(1)
	feed(t, e, "<C-w>j")
	index(2)
	feed(t, e, "<C-w>w")
	index(0)
	feed(t, e, "<C-w>q")
	if len(e.views) != 2 || e.views[0].W != 81 {
		t.Errorf("%d views, the first %d wide", len(e.views), e.views[0].W)
	}
	index(0)
	feed(t, e, ":q<ret>")
	index(0)
	if e.Quit() || len(e.views) != 1 {
		t.Error(":q should have closed only the view")
	}
	feed(t, e, "<C-w>q")
	wantError(t, e, "only view")
	e.Resize(19, 20)
	feed(t, e, "<C-w>v")
	wantError(t, e, "no room")
	feed(t, e, "<C-w>s<C-w>o")
	index(0)
}

// Views of one document stay where they are in the text when it changes in
// another.
func TestSplitsOfOneDocument(t *testing.T) {
	e := newTest(t, "#[l|]#ine 0\n"+strings.Repeat("line\n", 100))
	feed(t, e, "<C-w>s50Gzt<C-w>k")
	other := e.views[1]
	top, at := other.top, other.sel.Primary().From()
	feed(t, e, "Onew<esc>")
	if other.top != top+1 || other.sel.Primary().From() != at+4 {
		t.Errorf("top %d, at %d, want %d and %d", other.top, other.sel.Primary().From(), top+1, at+4)
	}
	feed(t, e, "%d")
	checkViews(t, e)
	feed(t, e, "u<C-w>jix<esc>")
	checkViews(t, e)
}

func TestSplitsAndBuffers(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	writeTestFile(t, a, "a\n", 0o644)
	writeTestFile(t, b, "b", 0o644)
	e := openTest(t, a)
	e.fail(e.runTyped("vs " + b))
	if len(e.views) != 2 || e.views[0].doc.path != a || e.views[1].doc.path != b {
		t.Fatal("the new view should show b")
	}
	feed(t, e, "ix<esc><C-w>h:wa<ret>") // b gets its line end out of focus
	wantFile(t, b, "xb\n")
	checkViews(t, e)
	e.fail(e.runTyped("o " + b))
	feed(t, e, ":bc<ret>") // b is in both
	if e.views[0].doc.path != a || e.views[1].doc.path != a || len(e.docs) != 1 {
		t.Error("b is still shown")
	}
	e.fail(e.runTyped("vs " + dir))
	wantError(t, e, "not a regular file")
	if len(e.views) != 2 {
		t.Errorf("%d views after failing to open a file", len(e.views))
	}
	feed(t, e, ":qa<ret>")
	if !e.Quit() {
		t.Error("did not quit")
	}
}

// A horizontal line takes a row, and keys and the mouse get past it.
func TestHorizontalLines(t *testing.T) {
	e := newTest(t, "#[o|]#ne\ntwo\nthree\n")
	e.options.HorizontalLines = true
	e.Resize(81, 20)
	feed(t, e, "<C-w>s<C-w>s")
	checkViews(t, e)
	for i, v := range e.views[1:] {
		if p := e.views[i]; v.Y != p.Y+p.H+1 {
			t.Errorf("view %d is at %d, after one that ends at %d", i+1, v.Y, p.Y+p.H)
		}
	}
	if last := e.views[2]; last.Y+last.H != 20 || e.view != last {
		t.Errorf("the last ends at %d", last.Y+last.H)
	}
	for _, c := range []struct {
		keys string
		want int
	}{{"<C-w>k", 1}, {"<C-w>k", 0}, {"<C-w>k", 0}, {"<C-w>j", 1}, {"<C-w>j", 2}, {"<C-w>j", 2}} {
		if feed(t, e, c.keys); e.view != e.views[c.want] {
			t.Errorf("%s does not go to view %d", c.keys, c.want)
		}
	}
	// The text goes before the line if there is not room for both.
	for h := 1; h < 24; h++ {
		e.Resize(81, h)
		if h >= 6 {
			checkViews(t, e)
			for i, v := range e.views {
				if v.H < 2 {
					t.Errorf("of %d rows view %d has %d", h, i, v.H)
				}
			}
		}
	}
}

// Without vertical lines the views have every column.
func TestNoVerticalLines(t *testing.T) {
	for _, none := range []bool{false, true} {
		e := newTest(t, "#[o|]#ne\ntwo\nthree\n")
		e.options.NoVerticalLines = none
		e.Resize(100, 20)
		feed(t, e, "<C-w>v<C-w>v e")
		calm(t, e)
		checkViews(t, e)
		if len(e.views) != 4 {
			t.Fatalf("there are %d views", len(e.views))
		}
		wide := 0
		for _, v := range e.views {
			wide += v.W
		}
		if want := map[bool]int{false: 97, true: 100}[none]; wide != want {
			t.Errorf("without lines: %v, the views have %d columns, want %d", none, wide, want)
		}
		e.focus(e.views[0])
		for _, c := range []struct {
			keys string
			want int
		}{{"<C-w>h", 0}, {"<C-w>l", 1}, {"<C-w>l", 2}, {"<C-w>l", 3}, {"<C-w>l", 3}, {"<C-w>h", 2}, {"<C-w>h", 1}, {"<C-w>h", 0}} {
			if feed(t, e, c.keys); e.view != e.views[c.want] {
				t.Errorf("without lines: %v, %s does not go to view %d", none, c.keys, c.want)
			}
		}
	}
}

// A document can change in one view while another, that showed it before, shows
// something else. Coming back to it there goes to the same place in the text.
func TestChangeWhileOtherViewIsAway(t *testing.T) {
	for _, c := range []struct{ keys, want string }{
		{"%d<C-w>w:bn<ret>", "#[|]#"},
		{"%d<C-w>w:bp<ret>", "#[|]#"},
		{"%d<C-w>w:bc<ret>", "#[|]#"},
		{"ggxd<C-w>w:bn<ret>", "two\n#[t|]#hree\n"},
		{"ggOnew<esc><C-w>w:bn<ret>", "new\none\ntwo\n#[t|]#hree\n"},
	} {
		e := newTest(t, "one\ntwo\n#[t|]#hree\n")
		feed(t, e, "<C-w>v:new<ret><C-w>w"+c.keys)
		if got := shown(e); got != c.want {
			t.Errorf("after %s: %q, want %q", c.keys, got, c.want)
		}
	}

	e := newTest(t, "#[|]#"+strings.Repeat("line\n", 200))
	e.Resize(80, 20)
	feed(t, e, "<C-w>v100ggzt")
	top := e.view.top
	feed(t, e, ":new<ret><C-w>wgg10xd<C-w>w:bn<ret>")
	if e.view.top != top-10 {
		t.Errorf("the first line is %d, want %d", e.view.top, top-10)
	}
}

// The empty document that heka begins with stays open as long as a view shows it, for what is
// typed there not to be lost.
func TestFirstDocumentInSplit(t *testing.T) {
	project(t, "a=one\n", "b=two\n")
	e := openTest(t)
	feed(t, e, ":vsplit<ret>:open a<ret><C-w>wihello<esc>")
	if d := e.view.doc; len(e.docs) != 2 || e.docs[0] != d || d.text.String() != "hello" || !d.Modified() {
		t.Fatalf("there are %d documents, and %q was typed in %s", len(e.docs), d.text.String(), d.Name())
	}
	feed(t, e, ":qa<ret>")
	if msg, isErr := e.Status(); e.Quit() || !isErr {
		t.Errorf(":qa leaves it: %q", msg)
	}

	// It goes with the last view that needs it, also when that is not the first to show a file.
	e = openTest(t)
	feed(t, e, ":vsplit<ret>:open a<ret><C-w>w:open b<ret>")
	if len(e.docs) != 2 || e.docs[0].Name() != "a" || e.docs[1].Name() != "b" {
		t.Errorf("there are %d documents, and the first is %s", len(e.docs), e.docs[0].Name())
	}
	e = openTest(t)
	feed(t, e, " e")
	if !e.view.isPanel() {
		t.Fatal("the explorer has no keys")
	}
	if err := e.Open("a"); err != nil || len(e.docs) != 1 || e.view.doc.Name() != "a" {
		t.Errorf("from the explorer there are %d documents, and %s is shown: %v", len(e.docs), e.view.doc.Name(), err)
	}

	// The same after the last file is closed in two views.
	e = openTest(t, "a")
	feed(t, e, ":vsplit<ret>:bc<ret>:open b<ret><C-w>w:bc<ret>")
	for _, v := range e.views {
		if !slices.Contains(e.docs, v.doc) {
			t.Errorf("a view shows %s, which is not open", v.doc.Name())
		}
	}
}
