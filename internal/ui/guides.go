package ui

import (
	"slices"

	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// drawGuides shows the indentation of a line by a symbol at each level that
// is left of its text. It leaves alone what is not blank.
func drawGuides(s *term.Screen, l *look, v *editor.View, row, indent int) {
	level := v.Doc().IndentWidth()
	for col := 0; col < indent; col += level {
		x := v.X + v.Gutter + col - v.Left()
		if x < v.X+v.Gutter || x >= v.X+v.W {
			continue
		}
		drawVirtual(s, x, v.Y+row, l.guides.Symbol, l.guide)
	}
}

// drawRulers shows the rulers over all rows of text, also below its end.
func drawRulers(s *term.Screen, l *look, v *editor.View) {
	for _, n := range l.rulers.Columns {
		x := v.X + v.Gutter + n - v.Left()
		if x < v.X+v.Gutter || x >= v.X+v.W {
			continue
		}
		for y := v.Y; y < v.Y+v.H-1; y++ {
			if l.rulers.Symbol != " " {
				drawVirtual(s, x, y, l.rulers.Symbol, l.ruler)
				continue
			}
			s.Restyle(x, y, func(st term.Style) term.Style {
				if st.Bg == l.text.Bg { // a selection stays as it is
					st.Bg = l.ruler
				}
				return st
			})
		}
	}
}

// drawVirtual draws a symbol that is not in the text, where that is blank.
func drawVirtual(s *term.Screen, x, y int, symbol string, colour term.Color) {
	c := s.Cell(x, y)
	if c.Text != " " || c.Width != 1 || c.Style.Attrs&term.Reverse != 0 {
		return
	}
	s.Set(x, y, symbol, term.Style{Fg: colour}.Over(c.Style))
}

// indentOf returns the display column that the text of a line starts at. A
// blank line has the indentation of the lines around it, the lesser of the two,
// for guides to go on through it.
func indentOf(t text.Rope, line, tab int) int {
	const (
		look = 100  // lines, past which nobody sees that they belong together
		most = 1000 // columns, as no screen is that wide
	)
	own := func(line int) (col int, blank bool) {
		for at, end := t.LineStart(line), t.LineEnd(line); at < end && col < most; at++ {
			switch t.Byte(at) {
			case ' ':
				col++
			case '\t':
				col += editor.CellWidth("\t", col, tab)
			default:
				return col, false
			}
		}
		return col, true
	}
	if col, blank := own(line); !blank {
		return col
	}
	near := func(by int) int {
		for n := line + by; n >= 0 && n < t.Lines() && n != line+by*look; n += by {
			if col, blank := own(n); !blank {
				return col
			}
		}
		return 0
	}
	return min(near(-1), near(1))
}

// virtual returns the colour for a symbol that is not in the text. Themes made
// for an editor that shows it by its background have only that.
func (l *look) virtual(scope string) term.Color {
	s, _ := l.theme.Find(scope)
	if i := slices.IndexFunc([]term.Color{s.Fg, s.Bg}, func(c term.Color) bool { return c != 0 && c != l.text.Bg }); i >= 0 {
		return []term.Color{s.Fg, s.Bg}[i]
	}
	return l.number.Fg
}
