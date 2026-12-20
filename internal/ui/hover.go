package ui

import (
	"fmt"

	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// drawHover shows what a language server says about what is at the cursor.
func drawHover(s *term.Screen, l *look, h *editor.Hover) {
	if h.W < 5 || h.H < 3 {
		return
	}
	s.Fill(h.X, h.Y, h.W, h.H, l.text)
	drawBorder(s, l, h.X, h.Y, h.W, h.H, "")
	if from, to, all := h.Place(); to-from+1 < all && !h.Fixed {
		more := fmt.Sprintf(" %d-%d of %d, C-d C-u ", from, to, all)
		if x := h.X + h.W - 2 - text.Width(more); x > h.X {
			s.Text(x, h.Y+h.H-1, h.X+h.W-1, more, l.border)
		}
	}
	for i, line := range h.Lines() {
		x, y, end := h.X+2, h.Y+1+i, h.X+h.W-2
		switch {
		case line.Rule:
			for x := h.X + 1; x < h.X+h.W-1; x++ {
				s.Set(x, y, "─", l.border)
			}
			s.Set(h.X, y, "├", l.border)
			s.Set(h.X+h.W-1, y, "┤", l.border)
		case line.Code != nil:
			t, styles := line.Code.Text(), l.styles(line.Code, line.From, line.To, nil)
			for at := line.From; at < line.To; {
				next := t.NextGrapheme(at)
				x = s.Text(x, y, end, t.Text(at, next), styles[at-line.From])
				at = next
			}
		default:
			for _, span := range line.Spans {
				style := l.text
				if span.Scope == editor.ActiveScope {
					style = l.active
				} else if st, ok := l.scope(span.Scope); ok {
					style = st.Over(l.text)
				}
				x = s.Text(x, y, end, span.Text, style)
			}
		}
	}
}
