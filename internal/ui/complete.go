package ui

import (
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// drawCompletion shows what the word being typed can become.
func drawCompletion(s *term.Screen, l *look, c *editor.Completion) {
	items, chosen := c.Rows()
	top, all := c.Place()
	for i, it := range items {
		y, end := c.Y+i, c.X+c.W
		style := l.menu
		if i == chosen {
			style = l.menuChosen
		}
		s.Fill(c.X, y, c.W, 1, style)
		dim := style
		if i != chosen {
			if st, ok := l.scope("comment"); ok && st.Fg != 0 && st.Fg != style.Bg {
				dim.Fg = st.Fg
			}
		}
		x := c.X + 1 + c.LabelW
		name := style
		if it.Deprecated {
			name.Attrs |= term.CrossedOut
		}
		label := fit(it.Label, c.LabelW)
		after := s.Text(c.X+1, y, min(x, end), label, name)
		s.Text(after, y, min(x, end), fit(it.Signature, c.LabelW-text.Width(label)), dim)
		x += 2
		if c.DetailW > 0 {
			s.Text(x, y, min(x+c.DetailW, end), fit(it.Beside(), c.DetailW), dim)
			x += c.DetailW + 2
		}
		if w := text.Width(it.Kind); end-1-w >= x {
			s.Text(end-1-w, y, end, it.Kind, dim)
		}
		// How far down the list this is, if it is longer.
		if all > len(items) && i == top*(len(items)-1)/(all-len(items)) {
			bar := style
			bar.Fg = l.border.Fg
			s.Set(end-1, y, "▐", bar)
		}
	}
	if h := c.About(); h != nil {
		drawHover(s, l, h)
	}
}

// fit cuts a text that is too wide.
func fit(s string, width int) string {
	if text.Width(s) <= width {
		return s
	}
	t := text.New(s)
	at := 0
	for next := at; ; at = next {
		next = t.NextGrapheme(at)
		if next == at || text.Width(t.Text(0, next)) > width-1 {
			return t.Text(0, at) + "…"
		}
	}
}
