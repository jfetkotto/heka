package ui

import (
	"fmt"

	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// drawPicker shows the picker in a box over everything else.
func drawPicker(s *term.Screen, ed *editor.Editor, l *look, p *editor.Picker) {
	if p.W < 4 || p.H < 4 {
		return
	}
	x0, y0, x1, y1 := p.X, p.Y, p.X+p.W-1, p.Y+p.H-1 // the border is on these
	s.Fill(x0, y0, p.W, p.H, l.text)
	divider := x0 + p.ListW + 1 // x1 if there is no preview
	for x := x0 + 1; x < x1; x++ {
		s.Set(x, y0, "─", l.border)
		s.Set(x, y1, "─", l.border)
		if x < divider {
			s.Set(x, y0+2, "─", l.border)
		}
	}
	for y := y0 + 1; y < y1; y++ {
		s.Set(x0, y, "│", l.border)
		s.Set(divider, y, "│", l.border)
		s.Set(x1, y, "│", l.border)
	}
	if divider < x1 {
		s.Set(divider, y0, "┬", l.border)
		s.Set(divider, y1, "┴", l.border)
	}
	s.Set(x0, y0, "┌", l.border)
	s.Set(x1, y0, "┐", l.border)
	s.Set(x0, y1, "└", l.border)
	s.Set(x1, y1, "┘", l.border)
	s.Set(x0, y0+2, "├", l.border)
	s.Set(divider, y0+2, "┤", l.border)
	s.Text(x0+2, y0, divider, " "+p.Title+" ", l.border)

	fit, all, loading := p.Counts()
	counts := fmt.Sprintf("%d/%d", fit, all)
	if loading {
		counts += "…"
	}
	right := divider - 1
	if from := right - text.Width(counts); from > x0+p.ListW/2 {
		s.Text(from, y0+1, divider, counts, l.number)
		right = from - 1
	}
	line, at := p.Line()
	x := x0 + 2
	for text.Width(line[:at]) >= right-x && at > 0 {
		n := text.New(line).NextGrapheme(0)
		line, at = line[n:], at-n
	}
	s.Text(x, y0+1, right, line, l.text)
	s.SetCursor(term.Cursor{X: x + text.Width(line[:at]), Y: y0 + 1, Shape: term.BarCursor})

	rows, chosen := p.Rows()
	for i, r := range rows {
		style := l.text
		if i == chosen {
			style = l.picked
			s.Fill(x0+1, y0+3+i, p.ListW, 1, style)
		}
		end := divider - 1
		if w := min(text.Width(r.Detail), p.ListW/2); w > 0 {
			dim := style
			dim.Fg = l.number.Fg
			drawItem(s, end-w, y0+3+i, end, r.Detail, true, nil, dim, dim)
			end -= w + 2
		}
		drawItem(s, x0+2, y0+3+i, end, r.Item, p.Paths, r.Places, style, l.match.Over(style))
	}
	if note := p.Note(); note != "" {
		s.Fill(x0+1, y1-1, p.ListW, 1, l.text)
		s.Text(x0+2, y1-1, divider-1, note, l.err)
	}

	if divider == x1 {
		return
	}
	if v, note := p.Preview(); v != nil {
		drawText(s, ed, l, v)
		name := v.Doc().Name()
		from := max(x1-2-text.Width(name), divider+3)
		s.Text(from-1, y0, x1, " ", l.border)
		drawItem(s, from, y0, x1-2, name, true, nil, l.border, l.border)
		s.Set(x1-2, y0, " ", l.border)
	} else {
		s.Text(divider+2, y0+1, x1, note, l.number)
	}
}

// drawItem shows an item with what was typed picked out. If it is too long it
// leaves out the end, but of a path the beginning, as the end has the name.
func drawItem(s *term.Screen, x, y, end int, item string, isPath bool, places []int, style, match term.Style) {
	t, at := text.New(item), 0
	over := text.Width(item) - (end - x)
	if over > 0 && !isPath {
		end--
		s.Text(end, y, end+1, "…", style)
	}
	if over > 0 && isPath {
		for over++; over > 0 && at < len(item); { // and one for the dots
			next := t.NextGrapheme(at)
			over -= text.Width(item[at:next])
			at = next
		}
		x = s.Text(x, y, end, "…", style)
	}
	for at < len(item) {
		next := t.NextGrapheme(at)
		for len(places) > 0 && places[0] < at {
			places = places[1:]
		}
		st := style
		if len(places) > 0 && places[0] < next {
			st = match
		}
		x = s.Text(x, y, end, item[at:next], st)
		at = next
	}
}
