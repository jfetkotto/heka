package ui

import (
	"fmt"
	"strconv"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// The styles, until there are themes. They use the terminal's own colours.
var (
	plain         = term.Style{}
	lineNumber    = term.Style{Fg: term.Palette(8)}
	currentNumber = term.Style{Fg: term.Palette(3)}
	selected      = term.Style{Bg: term.Palette(8)}
	otherCursor   = term.Style{Attrs: term.Reverse}
	statusBar     = term.Style{Attrs: term.Reverse}
	errorText     = term.Style{Fg: term.Palette(1)}
	promptLabel   = term.Style{Fg: term.Palette(4)}
)

// draw shows the editor on the screen.
func draw(s *term.Screen, ed *editor.Editor) {
	s.Clear(plain)
	w, h := s.Size()
	if w == 0 || h == 0 {
		return
	}
	v := ed.View()
	gutter := gutterWidth(v.Doc().Text())
	if gutter > w/2 {
		gutter = 0
	}
	rows := max(h-2, 0)
	ed.Resize(w-gutter, rows)
	drawText(s, ed, v, gutter, w, rows)
	if h >= 2 {
		drawStatus(s, ed, h-2, w)
	}
	drawMessage(s, ed, h-1, w)
}

// gutterWidth returns the columns that line numbers take, with a space on
// either side.
func gutterWidth(t text.Rope) int { return max(len(strconv.Itoa(t.Lines())), 3) + 2 }

func drawText(s *term.Screen, ed *editor.Editor, v *editor.View, x0, w, rows int) {
	t, sel := v.Doc().Text(), v.Selection()
	insert := ed.Mode() == editor.Insert
	primary := sel.Primary()
	cursor := primary.Cursor(t)
	if insert {
		cursor = primary.Head
	}
	current := t.Line(cursor)
	ranges := sel.Ranges()

	for y := range rows {
		line := v.Top() + y
		if line >= t.Lines() {
			break
		}
		start, end := t.LineStart(line), t.LineStart(line+1)
		empty := line > 0 && start == t.Len() // what follows the last line end
		if x0 > 0 && !empty {
			drawNumber(s, x0, y, line, current)
		}
		// Past the line's end is drawn too, since a cursor can be there.
		for len(ranges) > 0 && ranges[0].To() < start {
			ranges = ranges[1:]
		}
		drawLine(s, lineView{t, start, end, v.Left(), x0, w, y}, ranges, primary, cursor, insert)
	}
}

func drawNumber(s *term.Screen, x0, y, line, current int) {
	// Relative, but for the line the cursor is on.
	n, style := line-current, lineNumber
	if n < 0 {
		n = -n
	}
	if n == 0 {
		n, style = line+1, currentNumber
	}
	num := strconv.Itoa(n)
	s.Text(x0-1-len(num), y, x0, num, style)
}

// lineView is a line of text and where on the screen it goes.
type lineView struct {
	t          text.Rope
	start, end int // with its line ending
	left       int // the first display column shown
	x0, w, y   int
}

func drawLine(s *term.Screen, l lineView, ranges []edit.Range, primary edit.Range, cursor int, insert bool) {
	col := 0
	for at := l.start; ; {
		x := l.x0 + col - l.left
		if x >= l.w {
			return
		}
		style := plain
		for len(ranges) > 0 && ranges[0].To() < at {
			ranges = ranges[1:]
		}
		for _, r := range ranges {
			if r.From() > at {
				break
			}
			if at < r.To() {
				style = selected
			}
			if r != primary && at == cursorOf(l.t, r, insert) {
				style = otherCursor
				break
			}
		}
		if at == cursor && x >= l.x0 {
			shape := term.BlockCursor
			if insert {
				shape = term.BarCursor
			}
			s.SetCursor(term.Cursor{X: x, Y: l.y, Shape: shape})
		}
		if at >= l.end {
			if style != plain && x >= l.x0 {
				s.Set(x, l.y, " ", style) // a cursor at the end of the text
			}
			return
		}
		next := l.t.NextGrapheme(at)
		g := l.t.Text(at, next)
		width := editor.CellWidth(g, col)
		switch g {
		case "\n", "\r\n":
			if x >= l.x0 && style != plain {
				s.Set(x, l.y, " ", style)
			}
			return
		case "\t":
			for i := max(x, l.x0); i < min(x+width, l.w); i++ {
				st := style
				if i > x && style == otherCursor {
					st = selected // the cursor is one cell, not the whole tab
				}
				s.Set(i, l.y, " ", st)
			}
		default:
			if x >= l.x0 {
				s.Set(x, l.y, g, style)
			} else if x+width > l.x0 {
				s.Fill(l.x0, l.y, x+width-l.x0, 1, style)
			}
		}
		col += width
		at = next
	}
}

func cursorOf(t text.Rope, r edit.Range, insert bool) int {
	if insert {
		return r.Head
	}
	return r.Cursor(t)
}

func drawStatus(s *term.Screen, ed *editor.Editor, y, w int) {
	v := ed.View()
	d := v.Doc()
	s.Fill(0, y, w, 1, statusBar)
	left := fmt.Sprintf(" %s  %s", ed.Mode(), d.Name())
	if d.Modified() {
		left += " [+]"
	}
	t := d.Text()
	cursor := cursorOf(t, v.Selection().Primary(), ed.Mode() == editor.Insert)
	line := t.Line(cursor)
	right := fmt.Sprintf("%d:%d  %d%% ", line+1, editor.Column(t, cursor)+1, 100*(line+1)/t.Lines())
	if n := v.Selection().Len(); n > 1 {
		right = fmt.Sprintf("%d/%d sels  %s", v.Selection().PrimaryIndex()+1, n, right)
	}
	if p := ed.Pending(); p != "" {
		right = p + "  " + right
	}
	from := w - text.Width(right)
	end := s.Text(0, y, w, left, statusBar)
	if from > end {
		s.Text(from, y, w, right, statusBar)
	}
}

func drawMessage(s *term.Screen, ed *editor.Editor, y, w int) {
	if p := ed.Prompt(); p != nil {
		line, at := p.Line()
		x := s.Text(0, y, w, p.Label, promptLabel)
		// Keep the cursor in sight when the line is too long.
		for text.Width(line[:at]) >= w-x && at > 0 {
			n := text.New(line).NextGrapheme(0)
			line, at = line[n:], at-n
		}
		s.Text(x, y, w, line, plain)
		s.SetCursor(term.Cursor{X: x + text.Width(line[:at]), Y: y, Shape: term.BarCursor})
		return
	}
	msg, isErr := ed.Status()
	style := plain
	if isErr {
		style = errorText
	}
	s.Text(0, y, w, msg, style)
}
