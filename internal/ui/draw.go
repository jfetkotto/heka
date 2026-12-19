package ui

import (
	"fmt"
	"strconv"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// look is how things look: the styles of a theme, and the cursor's shapes.
type look struct {
	text                      term.Style // what all the others are drawn over
	number, currentNumber     term.Style
	selected, primarySelected term.Style
	cursor                    term.Style
	primaryCursor             term.Style
	ownCursor                 bool // whether the theme has a style for it
	status                    term.Style
	modes                     map[editor.Mode]term.Style
	message, err, prompt      term.Style
	shapes                    map[editor.Mode]term.CursorShape
}

func newLook(t *config.Theme, shape config.CursorShape) *look {
	l := &look{shapes: map[editor.Mode]term.CursorShape{
		editor.Normal: term.CursorShape(shape.Normal),
		editor.Select: term.CursorShape(shape.Select),
		editor.Insert: term.CursorShape(shape.Insert),
	}}
	l.text = t.Style("ui.text").Over(t.Style("ui.background"))
	over := func(scope string) term.Style { return t.Style(scope).Over(l.text) }
	l.number, l.currentNumber = over("ui.linenr"), over("ui.linenr.selected")
	// These go over the text, whatever its style.
	l.selected, l.primarySelected = t.Style("ui.selection"), t.Style("ui.selection.primary")
	l.cursor = t.Style("ui.cursor")
	if l.cursor == (term.Style{}) {
		l.cursor.Attrs = term.Reverse // it has to show somehow
	}
	l.primaryCursor, l.ownCursor = t.Find("ui.cursor.primary")
	if l.primaryCursor == l.cursor && l.cursor.Bg == 0 {
		// Nothing but reversed, which the terminal's own cursor does better.
		l.ownCursor = false
	}
	l.status = over("ui.statusline")
	l.modes = map[editor.Mode]term.Style{
		editor.Normal: t.Style("ui.statusline.normal").Over(l.status),
		editor.Select: t.Style("ui.statusline.select").Over(l.status),
		editor.Insert: t.Style("ui.statusline.insert").Over(l.status),
	}
	l.message, l.err, l.prompt = l.text, over("error"), over("ui.prompt")
	return l
}

// draw shows the editor on the screen.
func draw(s *term.Screen, ed *editor.Editor, l *look) {
	s.Clear(l.text)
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
	drawText(s, ed, l, v, gutter, w, rows)
	if h >= 2 {
		drawStatus(s, ed, l, h-2, w)
	}
	drawMessage(s, ed, l, h-1, w)
}

// gutterWidth returns the columns that line numbers take, with a space on
// either side.
func gutterWidth(t text.Rope) int { return max(len(strconv.Itoa(t.Lines())), 3) + 2 }

func drawText(s *term.Screen, ed *editor.Editor, l *look, v *editor.View, x0, w, rows int) {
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
			drawNumber(s, l, x0, y, line, current)
		}
		// Past the line's end is drawn too, since a cursor can be there.
		for len(ranges) > 0 && ranges[0].To() < start {
			ranges = ranges[1:]
		}
		drawLine(s, l, lineView{t, start, end, v.Left(), x0, w, y}, ranges, primary, cursor, ed.Mode())
	}
}

func drawNumber(s *term.Screen, l *look, x0, y, line, current int) {
	// Relative, but for the line the cursor is on.
	n, style := line-current, l.number
	if n < 0 {
		n = -n
	}
	if n == 0 {
		n, style = line+1, l.currentNumber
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

func drawLine(s *term.Screen, look *look, l lineView, ranges []edit.Range, primary edit.Range, cursor int, mode editor.Mode) {
	insert, shape := mode == editor.Insert, look.shapes[mode]
	col := 0
	for at := l.start; ; {
		x := l.x0 + col - l.left
		if x >= l.w {
			return
		}
		style, over := look.text, term.Style{}
		for len(ranges) > 0 && ranges[0].To() < at {
			ranges = ranges[1:]
		}
		isCursor := false // one that is drawn, and not the terminal's
		for _, r := range ranges {
			if r.From() > at {
				break
			}
			if at < r.To() {
				over = look.selected
				if r == primary {
					over = look.primarySelected
				}
			}
			if r != primary && at == cursorOf(l.t, r, insert) {
				over, isCursor = look.cursor, true
				break
			}
		}
		if at == cursor && x >= l.x0 {
			if shape == term.BlockCursor && look.ownCursor {
				over, isCursor = look.primaryCursor, true
			} else {
				s.SetCursor(term.Cursor{X: x, Y: l.y, Shape: shape})
			}
		}
		marked := over != term.Style{}
		style = over.Over(style)
		if at >= l.end {
			if marked && x >= l.x0 {
				s.Set(x, l.y, " ", style) // a cursor at the end of the text
			}
			return
		}
		next := l.t.NextGrapheme(at)
		g := l.t.Text(at, next)
		width := editor.CellWidth(g, col)
		switch g {
		case "\n", "\r\n":
			if x >= l.x0 && marked {
				s.Set(x, l.y, " ", style)
			}
			return
		case "\t":
			for i := max(x, l.x0); i < min(x+width, l.w); i++ {
				st := style
				if i > x && isCursor {
					st = look.selected.Over(look.text) // the cursor is one cell, not the whole tab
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

func drawStatus(s *term.Screen, ed *editor.Editor, l *look, y, w int) {
	v := ed.View()
	d := v.Doc()
	s.Fill(0, y, w, 1, l.status)
	x := s.Text(0, y, w, " "+ed.Mode().String()+" ", l.modes[ed.Mode()])
	left := " " + d.Name()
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
	end := s.Text(x, y, w, left, l.status)
	if from > end {
		s.Text(from, y, w, right, l.status)
	}
}

func drawMessage(s *term.Screen, ed *editor.Editor, l *look, y, w int) {
	if p := ed.Prompt(); p != nil {
		line, at := p.Line()
		x := s.Text(0, y, w, p.Label, l.prompt)
		// Keep the cursor in sight when the line is too long.
		for text.Width(line[:at]) >= w-x && at > 0 {
			n := text.New(line).NextGrapheme(0)
			line, at = line[n:], at-n
		}
		s.Text(x, y, w, line, l.message)
		s.SetCursor(term.Cursor{X: x + text.Width(line[:at]), Y: y, Shape: term.BarCursor})
		return
	}
	msg, isErr := ed.Status()
	style := l.message
	if isErr {
		style = l.err
	}
	s.Text(0, y, w, msg, style)
}
