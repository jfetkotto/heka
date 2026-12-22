package editor

import (
	"slices"
	"sort"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// minWrapped is the least number of columns to wrap lines in. With less there would be
// hardly a word in a row.
const minWrapped = 10

// rowStart is where a row of a wrapped line starts.
type rowStart struct {
	at    int // the offset in the text
	shown int // the display column in the line, with the hints before it
	col   int // that without hints
	shift int // how much hints before at take up, without those that are there
}

// wrappedLine is the rows of a line, and the hints that they are for.
type wrappedLine struct {
	rows  []rowStart
	hints [][2]int // where, and how wide
}

// wrappings are the lines that were wrapped so far, for a text and a width. A line can be
// very long, and each key needs its rows many times.
type wrappings struct {
	doc            *Document
	version, width int
	tab            int
	lines          map[int]wrappedLine
}

// rowPlace is a row of a line that shows.
type rowPlace struct{ line, part int }

func (p rowPlace) before(o rowPlace) bool {
	return p.line < o.line || p.line == o.line && p.part < o.part
}

// wrapped reports whether lines that are too long go on in the next row. They do not where
// views are compared, as their rows belong together, nor in a preview.
func (v *View) wrapped() bool {
	return v.wrap && v.compared == nil && !v.Preview && v.width >= minWrapped
}

// rowsOf returns the rows of a line. There is always one.
func (v *View) rowsOf(line int) []rowStart {
	c := &v.wrappings
	if c.doc != v.doc || c.version != v.doc.version || c.width != v.width || c.tab != v.doc.TabWidth() {
		*c = wrappings{v.doc, v.doc.version, v.width, v.doc.TabWidth(), map[int]wrappedLine{}}
	}
	hints := v.doc.lineHints(line)
	have, ok := c.lines[line]
	if !ok || !slices.EqualFunc(have.hints, hints, func(a [2]int, b InlayHint) bool { return a == [2]int{b.At, b.Width} }) {
		have = wrappedLine{rows: wrapLine(v.doc.text, line, v.width, v.doc.TabWidth(), hints)}
		for _, h := range hints {
			have.hints = append(have.hints, [2]int{h.At, h.Width})
		}
		c.lines[line] = have
	}
	return have.rows
}

// wrapLine returns where the rows of a line start, for them to have so many columns. They
// are parted after a space if there is one far enough to the right. The last column is
// only for spaces, for the next row not to start with one, and for the end of the line,
// as the cursor can be there.
func wrapLine(t text.Rope, line, width, tab int, hints []InlayHint) []rowStart {
	at, end := t.LineStart(line), t.LineEnd(line)
	rows := []rowStart{{at: at}}
	first := 0       // the column that the row starts in
	var gap rowStart // what follows the last space
	// put has room made for something that is so wide.
	put := func(here rowStart, wide int, space bool) {
		most := width - 1
		if space {
			most = width
		}
		if here.shown+wide-first > most && here.shown > first {
			if space || gap.shown-first < width/2 || here.shown+wide-gap.shown > most {
				gap = here
			}
			rows, first = append(rows, gap), gap.shown
		}
		if space {
			gap = rowStart{at: -1, shown: here.shown + wide}
		}
	}
	col, shift := 0, 0
	for {
		here := rowStart{at, col + shift, col, shift}
		if gap.at < 0 {
			gap = here // now it is known where that is
		}
		for ; len(hints) > 0 && hints[0].At <= at; hints = hints[1:] {
			put(here, hints[0].Width, false)
			shift += hints[0].Width
			here.shown += hints[0].Width
		}
		if at >= end {
			put(here, 1, true)
			return rows
		}
		if n := plainRun(t, at, end); n > 0 {
			if len(hints) > 0 {
				n = min(n, hints[0].At-at)
			}
			s, start := t.Chunk(at)
			for _, c := range []byte(s[at-start : at-start+n]) {
				if gap.at < 0 {
					gap = here
				}
				put(here, 1, c == ' ')
				at, col = at+1, col+1
				here = rowStart{at, col + shift, col, shift}
			}
			continue
		}
		next := t.NextGrapheme(at)
		g := t.Text(at, next)
		w := CellWidth(g, col, tab)
		put(here, w, g == "\t")
		at, col = next, col+w
	}
}

// partOf returns which of the rows a column of the line is in.
func partOf(rows []rowStart, shown int) int {
	return max(sort.Search(len(rows), func(i int) bool { return rows[i].shown > shown })-1, 0)
}

// placeOf returns the row that shows a place in the text. If it is in a closed fold, that
// is the last of the line that shows for it.
func (v *View) placeOf(off int) rowPlace {
	line := v.doc.text.Line(off)
	if shows := v.head(line); shows != line {
		return rowPlace{shows, len(v.rowsOf(shows)) - 1}
	}
	return rowPlace{line, partOf(v.rowsOf(line), v.doc.shownColumn(off))}
}

// first returns the row in the corner of the view.
func (v *View) first() rowPlace { return rowPlace{v.top, min(v.skip, len(v.rowsOf(v.top))-1)} }

// move returns the row that is so many further down, or up if it is less than none, or
// the last or first that there is. past is how many more it would have been.
func (v *View) move(p rowPlace, n int) (to rowPlace, past int) {
	for n > 0 {
		left := len(v.rowsOf(p.line)) - 1 - p.part
		if n <= left {
			return rowPlace{p.line, p.part + n}, 0
		}
		n -= left
		next := v.foldEnd(p.line) + 1
		if next >= v.doc.text.Lines() {
			return rowPlace{p.line, p.part + left}, n
		}
		p, n = rowPlace{next, 0}, n-1
	}
	for n < 0 {
		if -n <= p.part {
			return rowPlace{p.line, p.part + n}, 0
		}
		n += p.part
		if p.line == 0 {
			return rowPlace{}, n
		}
		line := v.head(p.line - 1)
		p, n = rowPlace{line, len(v.rowsOf(line)) - 1}, n+1
	}
	return p, 0
}

// rowOf returns which row of the view one is in. Of those that are far out of sight it only
// says that, and on which side.
func (v *View) rowOf(p rowPlace) int {
	from, to, sign := v.first(), p, 1
	if to.before(from) {
		from, to, sign = to, from, -1
	}
	n, far := 0, 2*v.height+1
	for from.line < to.line && n < far {
		n += len(v.rowsOf(from.line)) - from.part
		from = rowPlace{v.foldEnd(from.line) + 1, 0}
	}
	return sign * min(n+to.part-from.part, far)
}

// showPlace scrolls for a row to be so many from the top, as far as there are any.
func (v *View) showPlace(p rowPlace, row int) {
	p, _ = v.move(p, -row)
	v.top, v.skip = p.line, p.part
}

// at returns the row of the view that a place in the text is in, and how many columns it is
// from where the text starts there.
func (v *View) at(off int) (row, x int) {
	if !v.wrapped() {
		return v.RowOf(v.doc.text.Line(off)), v.doc.shownColumn(off) - v.left
	}
	p := v.placeOf(off)
	return v.rowOf(p), v.doc.shownColumn(off) - v.rowsOf(p.line)[p.part].shown
}

// offsetIn returns the start of the character in a column of a row, or the last there is.
func (v *View) offsetIn(p rowPlace, x int) int {
	rows := v.rowsOf(p.line)
	at := max(v.doc.atShownColumn(p.line, rows[p.part].shown+x), rows[p.part].at)
	if p.part+1 < len(rows) && at >= rows[p.part+1].at {
		at = max(v.doc.text.PrevGrapheme(rows[p.part+1].at), rows[p.part].at)
	}
	return at
}

// moveRows moves every cursor up or down by what is on the screen, which is not by lines
// if those are wrapped.
func (e *Editor) moveRows(v *View, n int) {
	if !v.wrapped() {
		e.moveLines(v, n)
		return
	}
	t, ranges, goals := v.doc.text, v.sel.Ranges(), v.goals
	if len(goals) != len(ranges) || !v.goalsInRows {
		goals = make([]int, len(ranges))
		for i, r := range ranges {
			_, goals[i] = v.at(e.headOf(t, r))
		}
	}
	i := 0
	sel := v.sel.Transform(func(r edit.Range) edit.Range {
		p, _ := v.move(v.placeOf(e.headOf(t, r)), n)
		i++
		return e.moveTo(t, r, v.offsetIn(p, goals[i-1]))
	})
	e.setSelection(v, sel)
	v.goals, v.goalsInRows = goals, true
}

// moveVertically is for the keys that go up and down. With a count they go by lines, as the
// numbers beside those say.
func (e *Editor) moveVertically(by int) {
	if e.count == 0 {
		e.moveRows(e.view, by)
		return
	}
	e.moveLines(e.view, by*e.times())
}

func (e *Editor) toggleSoftWrap() {
	e.options.SoftWrap = !e.options.SoftWrap
	if e.options.SoftWrap {
		e.say("long lines are wrapped")
	} else {
		e.say("long lines are not wrapped")
	}
}

// TextRow is what a row of a view shows.
type TextRow struct {
	Line   int
	Filler bool // it is left empty
	// First and Last are set for the first and last row of a line. They are both, unless
	// it is wrapped.
	First, Last bool
	// Left is the display column that is the first in sight, and Width how many there are.
	Left, Width int
	// At is where in the text to begin drawing, Col the column of that without hints, and
	// Shift what those before it take up. End is where the next row or line starts.
	At, Col, Shift, End int
}

// TextRows returns what the first n rows show, which is fewer if the text ends before.
func (v *View) TextRows(n int) (out []TextRow) {
	t := v.doc.text
	if !v.wrapped() {
		for row := range n {
			line := v.LineAt(row)
			if v.Filler(row) {
				out = append(out, TextRow{Line: line, Filler: true})
				continue
			}
			if line >= t.Lines() {
				break
			}
			out = append(out, TextRow{Line: line, First: true, Last: true, Left: v.left, Width: v.W - v.Gutter, At: t.LineStart(line), End: t.LineStart(line + 1)})
		}
		return out
	}
	p, past := v.first(), 0
	for len(out) < n && past == 0 {
		rows := v.rowsOf(p.line)
		r := rows[p.part]
		row := TextRow{Line: p.line, First: p.part == 0, Last: p.part == len(rows)-1, Left: r.shown, Width: v.W - v.Gutter, At: r.at, Col: r.col, Shift: r.shift, End: t.LineStart(p.line + 1)}
		if !row.Last {
			next := rows[p.part+1]
			row.End, row.Width = next.at, min(next.shown-r.shown, row.Width)
		}
		out = append(out, row)
		p, past = v.move(p, 1)
	}
	return out
}
