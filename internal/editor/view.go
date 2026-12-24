package editor

import (
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// View is a window on a document.
type View struct {
	jumps jumps
	grown []growth // what expanding the selection began from, to go back
	doc   *Document
	sel   edit.Selection
	// byLine is set while sel is what a command for whole lines has made it, as a last line that has
	// no end looks like any part of a line.
	byLine bool

	// Where it is on the screen, with its status line, and how many of its
	// columns are for line numbers.
	X, Y, W, H, Gutter int

	// Preview is set if it is only to look at, and has no cursor.
	Preview bool
	// Reveal is set if it is there to show the line that the selection is in.
	Reveal bool

	// The line and display column in its corner, and how many of each fit.
	top, left     int
	height, width int

	// compared is set if it is one of two views that are compared, and fillers are the
	// rows that are left empty for that, in their order. lead is how many of those above
	// the line in the corner are in sight. It is less than none if rows below that line
	// are not.
	compared *comparison
	fillers  []filler
	lead     int

	// wrap is set if lines that are too long go on in the next row, skip is how many rows
	// of the line in the corner are out of sight then.
	unnumbered bool // there is only room for signs at the left
	wrap       bool
	scrollOff  *ScrollOff // or nil for the usual
	skip       int
	wrappings  wrappings

	// goals are the display columns that moving up and down aims for, one for
	// each range. They outlive lines too short to have them, and are dropped
	// by any other motion. With goalsInRows they are from the start of the row.
	goals       []int
	goalsInRows bool
}

const (
	tabWidth  = 4 // unless something says otherwise
	scrollOff = 5
)

// ScrollOff is how much is kept in sight around the cursor: lines above and below it, and
// columns at its left and right.
type ScrollOff struct{ Lines, Columns int }

// margins returns how many lines and columns are kept around the cursor. If the view is too
// small for them the cursor is in its middle, which very large ones are for.
func (v *View) margins() (lines, columns int) {
	off := ScrollOff{Lines: scrollOff}
	if v.scrollOff != nil {
		off = *v.scrollOff
	}
	return min(off.Lines, max(v.height-1, 0)/2), min(off.Columns, max(v.width-1, 0)/2)
}

// Doc returns the document it shows.
func (v *View) Doc() *Document { return v.doc }

// Selection returns the selection.
func (v *View) Selection() edit.Selection { return v.sel }

// Top returns the first line shown.
func (v *View) Top() int { return v.top }

// Left returns the first display column shown.
func (v *View) Left() int { return v.left }

// CellWidth returns how many cells the grapheme takes when it starts at a
// display column. A tab goes on to the next multiple of tab.
func CellWidth(grapheme string, col, tab int) int {
	switch grapheme {
	case "\t":
		return tab - col%tab
	case "\n", "\r\n":
		return 1 // only seen when the cursor is on it
	}
	return term.Width(grapheme)
}

// Column returns the display column of off in its line, with tabs so wide. For the text of a
// document its own method is quicker.
func Column(t text.Rope, off, tab int) int {
	return columnFrom(t, t.LineStart(t.Line(off)), off, 0, tab)
}

// plainRun returns how many of the next bytes, up to end, are characters that surely take
// one column each. A line can have millions of them, as generated files do, and to look
// at each as a grapheme takes too long for something that each key needs.
func plainRun(t text.Rope, at, end int) int {
	s, start := t.Chunk(at)
	s = s[at-start:]
	whole := len(s) <= end-at
	if !whole {
		s = s[:end-at]
	}
	n := 0
	for n < len(s) && s[n] >= ' ' && s[n] < 0x7f {
		n++
	}
	if n < len(s) || whole {
		n-- // what follows can belong to it, such as an accent
	}
	return max(n, 0)
}

// atColumn returns the start of the grapheme that a display column of a line
// is in, or the end of the line if it is shorter.
func atColumn(t text.Rope, line, want, tab int) int {
	at, _ := atColumnFrom(t, mark{at: t.LineStart(line)}, t.LineEnd(line), want, tab)
	return at
}

// atColumnFrom is atColumn from a place on that is not past it, and returns the column that the
// grapheme starts in as well.
func atColumnFrom(t text.Rope, m mark, end, want, tab int) (at, col int) {
	at, col = m.at, m.col
	for at < end {
		if n := min(plainRun(t, at, end), want-col); n > 0 {
			at, col = at+n, col+n
			continue
		}
		next := t.NextGrapheme(at)
		w := CellWidth(t.Text(at, next), col, tab)
		if col+w > want {
			break
		}
		at, col = next, col+w
	}
	return at, col
}

// cursor returns where the primary cursor is. Inserting happens between
// characters, at the head.
func (e *Editor) cursor(v *View) int {
	r := v.sel.Primary()
	if e.mode == Insert {
		return r.Head
	}
	return r.Cursor(v.doc.text)
}

// follow scrolls as little as it takes to have the cursor in sight. Sideways
// it does not stay scrolled when the cursor can be seen without.
func (v *View) follow(cursor int) {
	if v.width == 0 {
		return // not on a screen yet
	}
	t := v.doc.text
	line := t.Line(cursor)
	off, side := v.margins()
	if v.wrapped() {
		p := v.placeOf(cursor)
		if row := v.rowOf(p); row < off {
			v.showPlace(p, off)
		} else if row > v.height-1-off {
			v.showPlace(p, v.height-1-off)
		}
		return
	}
	if row := v.RowOf(line); row < off {
		v.scrollTo(v.rowIn(line) - off)
	} else if row > v.height-1-off {
		v.scrollTo(v.rowIn(line) + off + 1 - v.height)
	}

	col := v.doc.shownColumn(cursor)
	fits := func() bool { return v.doc.atShownColumn(line, v.width) >= t.LineEnd(line) }
	if col < v.width-side || col < v.width && fits() { // there is nothing more to see of it
		v.left = 0
	} else if col < v.left+side {
		v.left = max(col-max(v.width/4, side), 0)
	} else if col >= v.left+v.width-side {
		v.left = max(col-min(v.width*3/4, v.width-1-side), 0)
	}
}

// scroll moves the view by lines, and the cursor only if it would go out of
// sight.
func (e *Editor) scroll(v *View, lines int) {
	if v.wrapped() {
		v.showPlace(v.first(), -lines)
	} else {
		v.scrollBy(lines)
	}
	off, _ := v.margins()
	row, _ := v.at(e.cursor(v))
	lo, hi := off, max(v.height-1-off, 0)
	if v.top == 0 && v.skip == 0 && v.firstRow() <= 0 {
		lo = 0
	}
	if to := max(min(row, hi), lo); to != row && v.wrapped() {
		e.moveRows(v, to-row)
	} else if to != row {
		e.moveLines(v, v.linesTo(v.doc.text.Line(e.cursor(v)), to-row))
	}
}

// page scrolls by lines and takes the cursor along.
func (e *Editor) page(v *View, lines int) {
	if v.wrapped() {
		v.showPlace(v.first(), -lines)
		e.moveRows(v, lines)
		return
	}
	line := v.doc.text.Line(e.cursor(v))
	v.scrollBy(lines)
	e.moveLines(v, v.linesTo(line, lines))
}

// moveLines moves every cursor up or down, aiming for its goal column.
func (e *Editor) moveLines(v *View, lines int) {
	t := v.doc.text
	ranges := v.sel.Ranges()
	goals := v.goals
	if len(goals) != len(ranges) || v.goalsInRows {
		goals = make([]int, len(ranges))
		for i, r := range ranges {
			goals[i] = v.doc.Column(e.headOf(t, r))
		}
	}
	i := 0
	sel := v.sel.Transform(func(r edit.Range) edit.Range {
		line := v.step(t.Line(e.headOf(t, r)), lines)
		to := v.doc.atColumn(line, goals[i])
		i++
		return e.moveTo(t, r, to)
	})
	e.setSelection(v, sel)
	v.goals, v.goalsInRows = goals, false
	if v.isExplorer() && e.mode != Select {
		e.toNames(v, true)
	}
}
