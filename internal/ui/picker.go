package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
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
	drawBorder(s, l, x0, y0, p.W, p.H, "")
	for x := x0 + 1; x < divider; x++ {
		s.Set(x, y0+2, "─", l.border)
	}
	if divider < x1 {
		for y := y0 + 1; y < y1; y++ {
			s.Set(divider, y, "│", l.border)
		}
		s.Set(divider, y0, "┬", l.border)
		s.Set(divider, y1, "┴", l.border)
	}
	s.Set(x0, y0+2, "├", l.border)
	s.Set(divider, y0+2, "┤", l.border)
	s.Text(x0+2, y0, divider, " "+p.Title+" ", l.border)

	fit, _, loading := p.Counts()
	counts := fmt.Sprintf("%d/%d", min(p.Chosen()+1, fit), fit)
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
		from := x0 + 2
		from = s.Text(from, y0+3+i, end, r.Mark, style)
		if r.Graph != "" {
			dim := style
			dim.Fg = l.number.Fg
			from = s.Text(from, y0+3+i, end, r.Graph, dim)
		}
		if r.Severity != 0 {
			sev := l.severities[r.Severity]
			dot := style
			dot.Fg = sev.plain.Fg
			from = s.Text(from, y0+3+i, end, sev.symbol+" ", dot)
		}
		drawItem(s, from, y0+3+i, end, r.Item, p.Paths, r.Places, style, l.match.Over(style))
	}
	if hint := p.Hint(); hint != "" {
		s.Text(x0+2, y0+p.H-1, divider, " "+hint+" ", l.border)
	}
	if note := p.Note(); note != "" {
		last := y0 + 2 + p.ListH
		s.Fill(x0+1, last, p.ListW, 1, l.text)
		s.Text(x0+2, last, divider-1, note, l.err)
	}

	px, py := p.PreviewAt()
	top := y0 // the line above it, which has its name
	if p.ListH < p.H-4 {
		top = py - 1
		for x := x0 + 1; x < x1; x++ {
			s.Set(x, top, "─", l.border)
		}
		s.Set(x0, top, "├", l.border)
		s.Set(x1, top, "┤", l.border)
	} else if divider == x1 {
		return
	}
	if lines, ok := p.Diff(); ok {
		drawDiff(s, l, lines, p.DiffTabWidth(), px, py, x1, y1)
	} else if v, note := p.Preview(); v != nil {
		drawText(s, ed, l, v)
		name := v.Doc().Name()
		from := max(x1-2-text.Width(name), px+2)
		s.Text(from-1, top, x1, " ", l.border)
		drawItem(s, from, top, x1-2, name, true, nil, l.border, l.border)
		s.Set(x1-2, top, " ", l.border)
	} else {
		s.Text(px+1, py, x1, note, l.number)
	}
}

// drawDiff shows a difference in the columns from x0 to x1 and the rows from y0
// to y1, which are not included. tab is how wide tabs are.
func drawDiff(s *term.Screen, l *look, lines []editor.DiffLine, tab, x0, y0, x1, y1 int) {
	if len(lines) == 0 {
		s.Text(x0+1, y0, x1, "the same as the text now", l.number)
		return
	}
	gutter := 0
	for _, d := range lines {
		gutter = max(gutter, len(strconv.Itoa(d.Number+1)))
	}
	y := y0 - 1
	for _, d := range lines {
		if y++; y >= y1 {
			return
		}
		sign, style := " ", l.text
		switch d.Kind {
		case editor.DiffGap:
			s.Text(x0+1+gutter-1, y, x1, "⋮", l.number)
			continue
		case editor.DiffNote:
			for i, part := range wrapped(d.Text, x1-x0-2) {
				if i > 0 {
					y++
				}
				if y < y1 {
					s.Text(x0+1, y, x1, part, l.text)
				}
			}
			continue
		case editor.DiffAdded:
			sign, style = "+", l.added
		case editor.DiffRemoved:
			sign, style = "-", l.removed
		}
		if d.Kind != editor.DiffAdded {
			num := strconv.Itoa(d.Number + 1)
			s.Text(x0+1+gutter-len(num), y, x1, num, l.number)
		}
		x := s.Text(x0+gutter+2, y, x1, sign+" ", style)
		styles := make([]term.Style, len(d.Text))
		for i := range styles {
			styles[i] = style
		}
		none := edit.Point(-1)
		drawLine(s, l, lineView{text.New(d.Text), 0, len(d.Text), 0, x, x1, y, styles, 0, nil, tab, 0, 0}, nil, none, -1, editor.Normal)
	}
}

// wrapped returns a line in parts that fit in a width, which end at spaces if they can.
func wrapped(line string, width int) (out []string) {
	for {
		t, end, space, used := text.New(line), 0, 0, 0
		for end < len(line) {
			next := t.NextGrapheme(end)
			used += text.Width(line[end:next])
			if used > width && end > 0 {
				break
			}
			if line[end] == ' ' {
				space = end
			}
			end = next
		}
		if end >= len(line) {
			return append(out, line)
		}
		if line[end] == ' ' {
			space = end // what does not fit is only that
		}
		if space > 0 && strings.TrimSpace(line[:space]) != "" {
			end = space
		}
		out = append(out, line[:end])
		line = strings.TrimLeft(line[end:], " ")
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
