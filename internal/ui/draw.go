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
	theme *config.Theme
	// scopes has the styles that were asked for so far, as finding one means
	// trying several names.
	scopes map[string]scopeStyle

	text                      term.Style // what all the others are drawn over
	number, currentNumber     term.Style
	selected, primarySelected term.Style
	cursor                    term.Style
	primaryCursor             term.Style
	ownCursor                 bool // whether the theme has a style for it
	status, statusInactive    term.Style
	separator                 term.Style
	modes                     map[editor.Mode]term.Style
	message, err, prompt      term.Style
	menu, menuChosen          term.Style
	shapes                    map[editor.Mode]term.CursorShape
}

type scopeStyle struct {
	style term.Style
	ok    bool
}

func newLook(t *config.Theme, shape config.CursorShape) *look {
	l := &look{theme: t, scopes: map[string]scopeStyle{}, shapes: map[editor.Mode]term.CursorShape{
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
	l.status, l.statusInactive = over("ui.statusline"), over("ui.statusline.inactive")
	l.separator = over("ui.window")
	l.modes = map[editor.Mode]term.Style{
		editor.Normal: t.Style("ui.statusline.normal").Over(l.status),
		editor.Select: t.Style("ui.statusline.select").Over(l.status),
		editor.Insert: t.Style("ui.statusline.insert").Over(l.status),
	}
	l.message, l.err, l.prompt = l.text, over("error"), over("ui.prompt")
	l.menu = over("ui.menu")
	l.menuChosen = t.Style("ui.menu.selected").Over(l.menu)
	if l.menuChosen == l.menu || l.menu.Attrs&term.Reverse != 0 {
		l.menuChosen.Attrs ^= term.Reverse // or it could not be told apart
	}
	return l
}

// styles returns the style of each byte in a part of a document.
func (l *look) styles(d *editor.Document, from, to int) []term.Style {
	out := make([]term.Style, to-from)
	for i := range out {
		out[i] = l.text
	}
	for _, s := range d.Highlights(from, to) {
		style, ok := l.scope(s.Scope)
		for i := s.From - from; ok && i < s.To-from; i++ {
			if s.Scope == "none" {
				out[i] = l.text // as outside what it is in
			} else {
				out[i] = style.Over(out[i])
			}
		}
	}
	return out
}

// scope returns the style that the theme has for a scope, and whether it has
// one.
func (l *look) scope(name string) (term.Style, bool) {
	s, ok := l.scopes[name]
	if !ok {
		s.style, s.ok = l.theme.Find(name)
		s.ok = s.ok || name == "none"
		l.scopes[name] = s
	}
	return s.style, s.ok
}

// draw shows the editor on the screen.
func draw(s *term.Screen, ed *editor.Editor, l *look) {
	s.Clear(l.text)
	w, h := s.Size()
	if w == 0 || h == 0 {
		return
	}
	ed.Resize(w, h-1)
	for _, v := range ed.Views() {
		if v.W <= 0 || v.H <= 0 {
			continue // there is no room for it
		}
		drawText(s, ed, l, v)
		drawStatus(s, ed, l, v)
		if x := v.X + v.W; x < w {
			for y := range v.H {
				s.Set(x, v.Y+y, "│", l.separator)
			}
		}
	}
	drawMessage(s, ed, l, h-1, w)
	if p := ed.Prompt(); p != nil {
		items, chosen := p.Menu()
		drawMenu(s, l, items, chosen, h-1, w)
	}
}

// menuRows is the most that a menu covers of the text, which is what a theme
// is judged by.
const menuRows = 10

// drawMenu shows the items in columns above row y. If there are too many, it
// shows as many as fit around the chosen one.
func drawMenu(s *term.Screen, l *look, items []string, chosen, y, w int) {
	rows := min(menuRows, y/2)
	if len(items) == 0 || rows == 0 {
		return
	}
	width := 0
	for _, it := range items {
		width = max(width, text.Width(it)+2)
	}
	width = min(width, w)
	columns := w / width
	rows = min(rows, (len(items)+columns-1)/columns)
	page := rows * columns
	first := max(chosen, 0) / page * page
	s.Fill(0, y-rows, w, rows, l.menu)
	for i := first; i < min(first+page, len(items)); i++ {
		x, row := (i-first)/rows*width, y-rows+(i-first)%rows
		style := l.menu
		if i == chosen {
			style = l.menuChosen
			s.Fill(x, row, width, 1, style)
		}
		s.Text(x+1, row, x+width, items[i], style)
	}
}

func drawText(s *term.Screen, ed *editor.Editor, l *look, v *editor.View) {
	t, sel := v.Doc().Text(), v.Selection()
	mode, primary := editor.Normal, sel.Primary()
	cursor := primary.Cursor(t)
	if v == ed.View() {
		mode = ed.Mode()
		cursor = cursorOf(t, primary, mode == editor.Insert)
	}
	current := t.Line(cursor)
	if v != ed.View() {
		// Only one view has the terminal's cursor. In others the primary one
		// is drawn like the rest.
		cursor, primary = -1, edit.Point(-1)
	}
	ranges := sel.Ranges()
	from := t.LineStart(v.Top())
	styles := l.styles(v.Doc(), from, t.LineStart(min(v.Top()+v.H-1, t.Lines())))

	for row := range v.H - 1 {
		line := v.Top() + row
		if line >= t.Lines() {
			break
		}
		start, end := t.LineStart(line), t.LineStart(line+1)
		empty := line > 0 && start == t.Len() // what follows the last line end
		if v.Gutter > 0 && !empty {
			drawNumber(s, l, v.X+v.Gutter, v.Y+row, line, current)
		}
		// Past the line's end is drawn too, since a cursor can be there.
		for len(ranges) > 0 && ranges[0].To() < start {
			ranges = ranges[1:]
		}
		drawLine(s, l, lineView{t, start, end, v.Left(), v.X + v.Gutter, v.X + v.W, v.Y + row, styles[start-from:]}, ranges, primary, cursor, mode)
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
	start, end int          // with its line ending
	left       int          // the first display column shown
	x0, x1, y  int          // the columns it has, up to x1, and the row
	styles     []term.Style // of each byte
}

func drawLine(s *term.Screen, look *look, l lineView, ranges []edit.Range, primary edit.Range, cursor int, mode editor.Mode) {
	insert, shape := mode == editor.Insert, look.shapes[mode]
	col := 0
	for at := l.start; ; {
		x := l.x0 + col - l.left
		if x >= l.x1 {
			return
		}
		style, over := look.text, term.Style{}
		if at < l.end {
			style = l.styles[at-l.start]
		}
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
			for i := max(x, l.x0); i < min(x+width, l.x1); i++ {
				st := style
				if i > x && isCursor {
					st = look.selected.Over(look.text) // the cursor is one cell, not the whole tab
				}
				s.Set(i, l.y, " ", st)
			}
		default:
			if x+width > l.x1 {
				s.Fill(max(x, l.x0), l.y, l.x1-max(x, l.x0), 1, style) // half of it would not fit
			} else if x >= l.x0 {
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

func drawStatus(s *term.Screen, ed *editor.Editor, l *look, v *editor.View) {
	d, x, y, end := v.Doc(), v.X, v.Y+v.H-1, v.X+v.W
	focused := v == ed.View()
	mode, style := editor.Normal, l.statusInactive
	if focused {
		mode, style = ed.Mode(), l.status
	}
	s.Fill(x, y, v.W, 1, style)
	if focused {
		x = s.Text(x, y, end, " "+mode.String()+" ", l.modes[mode])
	} else {
		x += len(" NOR ")
	}
	left := " " + d.Name()
	if d.Modified() {
		left += " [+]"
	}
	t := d.Text()
	cursor := cursorOf(t, v.Selection().Primary(), mode == editor.Insert)
	line := t.Line(cursor)
	right := fmt.Sprintf("%d:%d  %d%% ", line+1, editor.Column(t, cursor)+1, 100*(line+1)/t.Lines())
	if lang := d.Language(); lang != "" {
		right = lang + "  " + right
	}
	if n := v.Selection().Len(); n > 1 {
		right = fmt.Sprintf("%d/%d sels  %s", v.Selection().PrimaryIndex()+1, n, right)
	}
	if r := ed.Recording(); r != 0 && focused {
		right = "[" + string(r) + "]  " + right
	}
	if p := ed.Pending(); p != "" && focused {
		right = p + "  " + right
	}
	x = s.Text(min(x, end), y, end, left, style)
	if from := end - text.Width(right); from > x {
		s.Text(from, y, end, right, style)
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
