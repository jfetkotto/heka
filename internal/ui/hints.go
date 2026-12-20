package ui

import (
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// drawHints shows what can be typed next in a box at the bottom right, above
// row y. If there are too many for one column it has several, and if there are
// too many for those the last ones are left out.
func drawHints(s *term.Screen, l *look, typed string, hints []editor.Hint, y, w int) {
	rows := min(len(hints), y-2)
	if rows <= 0 || w < 10 {
		return
	}
	keys, width := 0, 0
	for _, h := range hints {
		keys = max(keys, text.Width(h.Keys))
	}
	for _, h := range hints {
		width = max(width, keys+2+text.Width(h.Doc)+2)
	}
	width = min(width, w-2)
	columns := min((len(hints)+rows-1)/rows, (w-2)/width)
	rows = min(rows, (len(hints)+columns-1)/columns)

	boxW, boxH := columns*width+2, rows+2
	x0, y0 := w-boxW, y-boxH
	s.Fill(x0, y0, boxW, boxH, l.text)
	drawBorder(s, l, x0, y0, boxW, boxH, typed)
	for i, h := range hints[:min(len(hints), rows*columns)] {
		x, row := x0+1+i/rows*width, y0+1+i%rows
		end := x + width - 1
		s.Text(x+1, row, end, h.Keys, l.match.Over(l.text))
		if from := x + 1 + keys + 2; from < end {
			drawItem(s, from, row, end, h.Doc, false, nil, l.text, l.text)
		}
	}
}

// drawBorder draws a box with a title.
func drawBorder(s *term.Screen, l *look, x, y, w, h int, title string) {
	x1, y1 := x+w-1, y+h-1
	for i := x + 1; i < x1; i++ {
		s.Set(i, y, "─", l.border)
		s.Set(i, y1, "─", l.border)
	}
	for i := y + 1; i < y1; i++ {
		s.Set(x, i, "│", l.border)
		s.Set(x1, i, "│", l.border)
	}
	s.Set(x, y, "┌", l.border)
	s.Set(x1, y, "┐", l.border)
	s.Set(x, y1, "└", l.border)
	s.Set(x1, y1, "┘", l.border)
	if title != "" {
		s.Text(x+2, y, x1, " "+title+" ", l.border)
	}
}
