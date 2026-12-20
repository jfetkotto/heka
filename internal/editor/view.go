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

	// goals are the display columns that moving up and down aims for, one for
	// each range. They outlive lines too short to have them, and are dropped
	// by any other motion.
	goals []int
}

const (
	tabWidth  = 4
	scrollOff = 5 // the lines kept in sight above and below the cursor
)

// Doc returns the document it shows.
func (v *View) Doc() *Document { return v.doc }

// Selection returns the selection.
func (v *View) Selection() edit.Selection { return v.sel }

// Top returns the first line shown.
func (v *View) Top() int { return v.top }

// Left returns the first display column shown.
func (v *View) Left() int { return v.left }

// CellWidth returns how many cells the grapheme takes when it starts at a
// display column.
func CellWidth(grapheme string, col int) int {
	switch grapheme {
	case "\t":
		return tabWidth - col%tabWidth
	case "\n", "\r\n":
		return 1 // only seen when the cursor is on it
	}
	return term.Width(grapheme)
}

// Column returns the display column of off in its line.
func Column(t text.Rope, off int) int {
	col := 0
	for at := t.LineStart(t.Line(off)); at < off; {
		next := t.NextGrapheme(at)
		col += CellWidth(t.Text(at, next), col)
		at = next
	}
	return col
}

// atColumn returns the start of the grapheme that a display column of a line
// is in, or the end of the line if it is shorter.
func atColumn(t text.Rope, line, want int) int {
	at, end, col := t.LineStart(line), t.LineEnd(line), 0
	for at < end {
		next := t.NextGrapheme(at)
		col += CellWidth(t.Text(at, next), col)
		if col > want {
			break
		}
		at = next
	}
	return at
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
	off := min(scrollOff, max(v.height-1, 0)/2)
	if row := v.RowOf(line); row < off {
		v.scrollTo(v.rowIn(line) - off)
	} else if row > v.height-1-off {
		v.scrollTo(v.rowIn(line) + off + 1 - v.height)
	}

	col := v.doc.shownColumn(cursor)
	if col < v.width {
		v.left = 0
	} else if col < v.left {
		v.left = max(col-v.width/4, 0)
	} else if col >= v.left+v.width {
		v.left = max(col-v.width*3/4, 0)
	}
}

// scroll moves the view by lines, and the cursor only if it would go out of
// sight.
func (e *Editor) scroll(v *View, lines int) {
	t := v.doc.text
	v.scrollBy(lines)
	off := min(scrollOff, max(v.height-1, 0)/2)
	line := t.Line(e.cursor(v))
	row := v.RowOf(line)
	lo, hi := off, max(v.height-1-off, 0)
	if v.firstRow() <= 0 {
		lo = 0
	}
	if to := max(min(row, hi), lo); to != row {
		e.moveLines(v, v.linesTo(line, to-row))
	}
}

// page scrolls by lines and takes the cursor along.
func (e *Editor) page(v *View, lines int) {
	line := v.doc.text.Line(e.cursor(v))
	v.scrollBy(lines)
	e.moveLines(v, v.linesTo(line, lines))
}

// moveLines moves every cursor up or down, aiming for its goal column.
func (e *Editor) moveLines(v *View, lines int) {
	t := v.doc.text
	ranges := v.sel.Ranges()
	goals := v.goals
	if len(goals) != len(ranges) {
		goals = make([]int, len(ranges))
		for i, r := range ranges {
			goals[i] = Column(t, e.headOf(t, r))
		}
	}
	i := 0
	sel := v.sel.Transform(func(r edit.Range) edit.Range {
		line := v.step(t.Line(e.headOf(t, r)), lines)
		to := atColumn(t, line, goals[i])
		i++
		return e.moveTo(t, r, to)
	})
	e.setSelection(v, sel)
	v.goals = goals
}
