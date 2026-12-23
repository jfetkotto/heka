package editor

import (
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
)

// addBlankLines puts empty lines above or below the selected ones, as many as the count. The
// selection stays on what it was on.
func (e *Editor) addBlankLines(above bool) {
	v, d := e.view, e.view.doc
	if d.hex != nil {
		e.fail(errNotInHex)
		return
	}
	t := d.text
	var blocks [][2]int // the first and the last line of each, as several cursors can share some
	for _, r := range v.sel.Ranges() {
		first, last := lines(t, r)
		first, last = v.head(first), v.foldEnd(last)
		if n := len(blocks); n > 0 && first <= blocks[n-1][1] {
			blocks[n-1][1] = max(blocks[n-1][1], last)
			continue
		}
		blocks = append(blocks, [2]int{first, last})
	}
	if e.tooMuch(e.times(), len(blocks)*len(d.eol)) {
		return
	}
	s := strings.Repeat(d.eol, e.times())
	var changes []edit.Change
	for _, b := range blocks {
		at := t.LineStart(b[0])
		if !above {
			// Not at the end of the line but after it, for a selected line ending to stay the
			// end of the selection.
			if at = t.LineEnd(b[1]); b[1] < t.Lines()-1 {
				at = t.LineStart(b[1] + 1)
			}
		}
		changes = append(changes, edit.Change{From: at, To: at, Text: s})
	}
	c, err := edit.NewChangeSet(t.Len(), changes...)
	if err != nil {
		e.fail(err)
		return
	}
	e.apply(c, v.sel.Transform(func(r edit.Range) edit.Range {
		by := 0
		for _, x := range changes {
			if x.From <= r.From() && (above || x.From < t.Len()) {
				by += len(s)
			}
		}
		return edit.Range{Anchor: r.Anchor + by, Head: r.Head + by}
	}))
}
