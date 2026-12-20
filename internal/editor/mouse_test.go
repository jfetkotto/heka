package editor

import (
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/term"
)

// mouse does something at a place in the text of the first view.
func mouse(e *Editor, a term.MouseAction, x, y int) {
	e.HandleMouse(term.MouseEvent{X: x + 5, Y: y, Action: a})
}

func TestMouse(t *testing.T) {
	e := newTest(t, "#[o|]#ne two\n\tx\n漢字\n")
	want := func(s string) {
		t.Helper()
		if got := shown(e); got != s {
			t.Errorf("got %q, want %q", got, s)
		}
	}
	mouse(e, term.MousePress, 4, 0)
	want("one #[t|]#wo\n\tx\n漢字\n")
	mouse(e, term.MouseDrag, 6, 0)
	want("one #[two|]#\n\tx\n漢字\n")
	mouse(e, term.MouseDrag, 1, 0)
	want("o#[|ne t]#wo\n\tx\n漢字\n")
	mouse(e, term.MouseDrag, 4, 1)
	want("one #[two\n\tx|]#\n漢字\n")
	mouse(e, term.MouseRelease, 4, 1)
	mouse(e, term.MouseDrag, 0, 0)
	want("one #[two\n\tx|]#\n漢字\n")

	mouse(e, term.MousePress, 2, 1) // in the middle of a tab
	want("one two\n#[\t|]#x\n漢字\n")
	mouse(e, term.MousePress, 3, 2) // the right half of a wide character
	want("one two\n\tx\n漢#[字|]#\n")
	mouse(e, term.MousePress, 50, 0) // past the end of a line
	want("one two#[\n|]#\tx\n漢字\n")
	mouse(e, term.MousePress, -3, 15) // past the last line, and on the line numbers
	want("one two\n\tx\n#[漢|]#字\n")
	e.HandleMouse(term.MouseEvent{X: 5, Y: 0, Mod: term.Alt})
	want("#[o|]#ne two\n\tx\n#(漢|)#字\n")

	mouse(e, term.MousePress, 1, 0)
	feed(t, e, "i")
	mouse(e, term.MousePress, 3, 0)
	feed(t, e, "X")
	if e.Mode() != Insert {
		t.Error("a click left insert mode")
	}
	want("oneX#[|]# two\n\tx\n漢字\n")
	feed(t, e, "<esc>2g")
	mouse(e, term.MousePress, 0, 0)
	if e.Pending() != "" {
		t.Error("the keys typed before a click still count")
	}
	feed(t, e, "/")
	mouse(e, term.MousePress, 3, 0)
	feed(t, e, "<esc>")
	want("#[o|]#neX two\n\tx\n漢字\n")
}

func TestMouseAndSplits(t *testing.T) {
	e := newTest(t, "#[l|]#ine\n"+strings.Repeat("line\n", 100))
	feed(t, e, "<C-w>v")
	left, right := e.views[0], e.views[1]
	mouse(e, term.WheelDown, 3, 3)
	if left.top != 3 || right.top != 0 || e.view != right {
		t.Errorf("tops are %d and %d", left.top, right.top)
	}
	checkViews(t, e)
	mouse(e, term.WheelUp, 3, 3)
	mouse(e, term.WheelUp, 3, 3)
	if left.top != 0 {
		t.Errorf("top is %d after scrolling up", left.top)
	}
	mouse(e, term.MousePress, 2, 4)
	if e.view != left || left.doc.text.Line(e.cursor(left)) != 4 {
		t.Error("a click should go to its view")
	}
	mouse(e, term.MouseDrag, 60, 6) // into the other view
	if e.view != left || right.sel.Primary().Len() > 1 {
		t.Error("a drag should stay in its view")
	}
	mouse(e, term.MouseRelease, 60, 6)
	e.HandleMouse(term.MouseEvent{X: right.X, Y: right.Y + right.H - 1})
	if e.view != right {
		t.Error("a click on the status line should go to its view")
	}
	e.HandleMouse(term.MouseEvent{X: left.X + left.W, Y: 1}) // between them
	e.HandleMouse(term.MouseEvent{X: 500, Y: 500})
	checkViews(t, e)
}
