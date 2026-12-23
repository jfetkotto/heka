package editor

import (
	"sort"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// markEvery is about how many bytes there are from one mark to the next.
const markEvery = 512

// mark is a place in a line and the display column that it has.
type mark struct{ at, col int }

// columns has marks in the long lines of a text, as far as they were needed. A generated file can
// have all its text in one line, and a key or a frame asks for the columns of many places in it:
// each is found from the mark before it, and not from the start of the line.
type columns struct {
	text  text.Rope
	tab   int
	lines map[int][]mark
}

// change keeps the marks that are before a change and in its line, for typing at the end of a long
// line not to go through all of it for each key.
func (m *columns) change(old, now text.Rope, c edit.ChangeSet) {
	if m.lines == nil || m.text != old {
		return // they are of another text, and will be made again
	}
	kept := map[int][]mark{}
	for first := range c.Changes() {
		line := old.Line(first.From)
		marks := m.lines[line]
		n := sort.Search(len(marks), func(i int) bool { return marks[i].at >= first.From })
		kept[line] = marks[:n:n]
		break
	}
	m.text, m.lines = now, kept
}

// markBefore returns the last mark of a line that is not past what is looked for.
func (d *Document) markBefore(line int, past func(mark) bool) mark {
	t, tab, c := d.text, d.TabWidth(), &d.columns
	last, end := mark{at: t.LineStart(line)}, t.LineEnd(line)
	if end-last.at <= markEvery {
		return last
	}
	if c.lines == nil || c.text != t || c.tab != tab {
		*c = columns{t, tab, map[int][]mark{}}
	}
	marks := c.lines[line]
	if len(marks) == 0 {
		marks = append(marks, last)
	}
	for last = marks[len(marks)-1]; !past(last) && last.at < end; {
		last = last.on(t, min(last.at+markEvery, end), end, tab)
		marks = append(marks, last)
	}
	c.lines[line] = marks
	return marks[max(sort.Search(len(marks), func(i int) bool { return past(marks[i]) })-1, 0)]
}

// on returns the first place from an offset on where a character starts, with its column. m is one
// before that, and end is where the line ends.
func (m mark) on(t text.Rope, off, end, tab int) mark {
	for m.at < off {
		if n := min(plainRun(t, m.at, end), off-m.at); n > 0 {
			m.at, m.col = m.at+n, m.col+n
			continue
		}
		next := t.NextGrapheme(m.at)
		m.col += CellWidth(t.Text(m.at, next), m.col, tab)
		m.at = next
	}
	return m
}

// Column returns the display column of a place in its line.
func (d *Document) Column(off int) int {
	m := d.markBefore(d.text.Line(off), func(m mark) bool { return m.at > off })
	return columnFrom(d.text, m.at, off, m.col, d.TabWidth())
}

// AtColumn returns the start of the grapheme that a display column of a line is in, and the column
// of that, or the end of the line if it is shorter.
func (d *Document) AtColumn(line, want int) (at, col int) {
	m := d.markBefore(line, func(m mark) bool { return m.col > want })
	return atColumnFrom(d.text, m, d.text.LineEnd(line), want, d.TabWidth())
}

func (d *Document) atColumn(line, want int) int {
	at, _ := d.AtColumn(line, want)
	return at
}
