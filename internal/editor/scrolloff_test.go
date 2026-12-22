package editor

import (
	"strings"
	"testing"
)

func scrolled(t *testing.T, s string, off *ScrollOff) *Editor {
	t.Helper()
	e := newTest(t, s)
	e.options.ScrollOff = off
	e.Resize(45, 21) // 40 columns and 20 lines of text
	if v := e.view; v.width != 40 || v.height != 20 {
		t.Fatalf("the view has %d columns and %d lines", v.width, v.height)
	}
	return e
}

func TestScrollOff(t *testing.T) {
	for _, c := range []struct {
		off  *ScrollOff
		keys string
		top  int
	}{
		{nil, "14j", 0}, {nil, "15j", 1}, {nil, "40jzt", 35},
		{&ScrollOff{Lines: 0}, "19j", 0}, {&ScrollOff{Lines: 0}, "20j", 1}, {&ScrollOff{Lines: 0}, "40jzt", 40}, {&ScrollOff{Lines: 0}, "40jzt3k", 37},
		{&ScrollOff{Lines: 3}, "16j", 0}, {&ScrollOff{Lines: 3}, "17j", 1}, {&ScrollOff{Lines: 3}, "40jzt", 37},
		{&ScrollOff{Lines: 999}, "10j", 0}, {&ScrollOff{Lines: 999}, "40j", 30}, {&ScrollOff{Lines: 999}, "40jk", 30}, {&ScrollOff{Lines: 999}, "40j3k", 28},
	} {
		e := scrolled(t, "#[a|]#"+strings.Repeat("\nb", 90), c.off)
		feed(t, e, c.keys)
		if e.view.top != c.top {
			t.Errorf("%+v, %s: the first line is %d, want %d", c.off, c.keys, e.view.top, c.top)
		}
	}
}

func TestHScrollOff(t *testing.T) {
	long := "#[a|]#" + strings.Repeat("b", 199) + "\n"
	for _, c := range []struct {
		columns    int
		keys       string
		text       string
		wrap       bool
		want, left int
	}{
		{0, "39l", long, false, 39, 0}, {0, "40l", long, false, 40, 10},
		{8, "31l", long, false, 31, 0}, {8, "32l", long, false, 32, 2},
		{8, "32l", "#[a|]#" + strings.Repeat("b", 36) + "\n", false, 32, 0}, // all of it is in sight
		{8, "100l", long, false, 100, 70}, {8, "100l22h", long, false, 78, 70}, {8, "100l23h", long, false, 77, 67},
		{999, "100l", long, false, 100, 80}, {999, "100l5h", long, false, 95, 76},
		{8, "100l", long, true, 100, 0},
	} {
		e := scrolled(t, c.text, &ScrollOff{Columns: c.columns})
		e.options.SoftWrap = c.wrap
		feed(t, e, c.keys)
		if col := e.view.doc.shownColumn(e.cursor(e.view)); col != c.want || e.view.left != c.left {
			t.Errorf("%d columns, %s (wrap: %v): the cursor is in column %d with %d at the left, want %d with %d", c.columns, c.keys, c.wrap, col, e.view.left, c.want, c.left)
		}
	}
	// Wherever the cursor goes, it has its columns around it if there is that much of the line.
	for _, columns := range []int{0, 1, 8, 19, 999} {
		e := scrolled(t, long, &ScrollOff{Columns: columns})
		side := min(columns, 19)
		for _, keys := range []string{"70l", "3h", "40h", "l", "90l", "gl", "20h", "gh", "33l", "9l", "150l", "60h"} {
			feed(t, e, keys)
			col, left := e.view.doc.shownColumn(e.cursor(e.view)), e.view.left
			if col-left < min(side, col) || col > left+39-side {
				t.Errorf("%d columns, after %s: column %d with %d at the left", columns, keys, col, left)
			}
		}
	}
}
