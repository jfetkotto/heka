package editor

import (
	"errors"

	"github.com/jfetkotto/heka/internal/edit"
)

// visited is the place that goto_last_change went to last, for the next time to go on from there.
type visited struct {
	version, at int
	n           int // which place it is, the latest being 0
}

// gotoLastChange goes to where the text was changed last, or if the cursor is there to the
// change before that. Changes on lines next to each other are one place.
func (e *Editor) gotoLastChange() {
	v, d := e.view, e.view.doc
	if d.hex != nil {
		e.fail(errNotInHex)
		return
	}
	t, here := d.text, e.cursor(v)
	next := e.times() - 1
	again := d.visited != nil && d.visited.version == d.version && d.visited.at == here
	if again {
		next += d.visited.n + 1
	}
	lines := map[int]bool{} // of all changes so far
	to, n := -1, -1
	all := d.history.Changed(func(at int, added bool) bool {
		at = min(at, t.Len())
		line := t.Line(at)
		// To the last character of what was typed. A line without any has nothing before its end.
		if start := t.LineStart(line); at > start && (added || at == t.LineEnd(line)) {
			at = t.PrevGrapheme(at)
		} else if added && at > 0 && t.LineEnd(line) > start {
			at = t.PrevGrapheme(at) // whole lines, which end before this one
			line = t.Line(at)
		}
		beside := lines[line-1] || lines[line] || lines[line+1]
		lines[line] = true
		if beside {
			return true
		}
		if n < 0 && !again && t.Line(here) == line {
			next++ // nobody asks for where they are
		}
		to, n = at, n+1
		return n < next
	})
	switch {
	case n < 0:
		e.fail(errors.New("nothing was changed in this file yet"))
		return
	case n == 0 && next > 0 && t.Line(here) == t.Line(to), again && n == d.visited.n:
		if !all {
			e.miss("the changes before this one are too long ago to look for")
			return
		}
		e.miss("there is no change before this one")
		return
	}
	e.jump(func() { e.setSelection(v, edit.Select(0, e.moveTo(t, v.sel.Primary(), to))) })
	d.visited = &visited{d.version, e.cursor(v), n}
}
