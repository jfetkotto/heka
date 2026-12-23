package editor

import (
	"errors"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// alignSelections puts spaces before selections for them to start in the same column: the first
// ones of all lines, then the second ones, and so on. It only adds spaces, as those that are there
// can be meant to be.
func (e *Editor) alignSelections() error {
	v, d := e.view, e.view.doc
	if d.hex != nil {
		return errNotInHex
	}
	t, tab := d.text, d.TabWidth()
	ranges := v.sel.Ranges()
	var rows [][]int // the selections on each line that has any
	last, most := -1, 0
	for i, r := range ranges {
		first, end := lines(t, r)
		if first != end {
			return errors.New("a selection goes over several lines: s selects what to align in it")
		}
		if first != last {
			rows, last = append(rows, nil), first
		}
		row := &rows[len(rows)-1]
		*row = append(*row, i)
		most = max(most, len(*row))
	}
	if len(rows) < 2 {
		return errors.New("select something on each of the lines to align, as with s or C")
	}

	spaces := make([]int, len(ranges))
	at, col := make([]int, len(rows)), make([]int, len(rows)) // how far each line is done
	for i, row := range rows {
		at[i] = t.LineStart(t.Line(ranges[row[0]].From()))
	}
	for n := range most {
		want := 0
		for i, row := range rows {
			if n < len(row) {
				from := ranges[row[n]].From()
				// Spaces before a tab can make it narrower, so what was added counts here.
				at[i], col[i] = from, columnFrom(t, at[i], from, col[i], tab)
				want = max(want, col[i])
			}
		}
		for i, row := range rows {
			if n < len(row) {
				spaces[row[n]], col[i] = want-col[i], want
			}
		}
	}

	all := 0
	for _, n := range spaces {
		all += n
	}
	if all > maxAdded {
		return errTooMuch // one of the lines is very long
	}

	var changes []edit.Change
	after := make([]edit.Range, len(ranges))
	by := 0
	for i, r := range ranges {
		if n := spaces[i]; n > 0 {
			changes = append(changes, edit.Change{From: r.From(), To: r.From(), Text: strings.Repeat(" ", n)})
			by += n
		}
		after[i] = edit.Range{Anchor: r.Anchor + by, Head: r.Head + by}
	}
	e.reorder(changes, edit.Select(v.sel.PrimaryIndex(), after...), "the selections are aligned already")
	return nil
}

// columnFrom returns the display column of an offset, from that of one before it on its line.
func columnFrom(t text.Rope, at, off, col, tab int) int {
	for at < off {
		if n := plainRun(t, at, off); n > 0 {
			at, col = at+n, col+n
			continue
		}
		next := t.NextGrapheme(at)
		col += CellWidth(t.Text(at, next), col, tab)
		at = next
	}
	return col
}
