package ui

import (
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// drawStart shows the logo and the menu in the middle of a view that has
// nothing else to show.
func drawStart(s *term.Screen, l *look, items []editor.StartItem, chosen int, v *editor.View) {
	const gap, menuWidth = 2, 50
	w, h := v.W, v.H-1
	if l.logos == nil {
		l.logos = newLogos(l.text)
	}
	height := len(items)
	var picture *logo
	for i := range l.logos {
		if p := l.logos[i].withImage(s.Graphics(), l.text); p.w+2 <= w && p.h+gap+height <= h {
			picture = &p
			break
		}
	}
	if picture != nil {
		height += picture.h + gap
	}
	y := v.Y + max(h-height, 0)/2
	if picture != nil {
		picture.draw(s, v.X+(w-picture.w)/2, y)
		y += picture.h + gap
	}
	width := min(menuWidth, w)
	x := v.X + (w-width)/2
	for i, it := range items[:min(len(items), h)] {
		style := l.text
		if i == chosen {
			style = l.picked
			s.Fill(x, y+i, width, 1, style)
		}
		key := l.label
		if style.Attrs&term.Reverse != 0 {
			key = style
		} else if style != l.text {
			key = term.Style{Fg: l.label.Fg, Attrs: term.Bold}.Over(style)
		}
		end := x + width - 1
		s.Text(x+1, y+i, end, it.Key, key)
		from := s.Text(x+4, y+i, end, it.Label, style)
		if n := min(text.Width(it.Detail), end-from-2); n > 1 || n == 1 && len(it.Detail) == 1 {
			dim := style
			dim.Fg = l.number.Fg
			drawItem(s, end-n, y+i, end, it.Detail, true, nil, dim, dim)
		}
	}
}
