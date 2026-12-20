package ui

import (
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// tabSpan is where a tab is on the screen: in the columns from x0 up to x1.
type tabSpan struct {
	x0, x1 int
	doc    *editor.Document
}

// drawTabs shows the open documents in the first row, and notes in the look
// where they are.
func drawTabs(s *term.Screen, l *look, tabs []editor.Tab, w int) {
	l.tabs = nil
	if len(tabs) == 0 {
		return
	}
	filled, thin := l.bufferline.SectionSeparators, l.bufferline.ComponentSeparators
	var pieces []piece
	x, active := 0, tabSpan{}
	add := func(p piece) {
		pieces = append(pieces, p)
		x += text.Width(p.text)
	}
	for i, t := range tabs {
		style := l.tab
		if t.Active {
			style = l.tabActive
		}
		if i > 0 {
			before := l.tab
			if tabs[i-1].Active {
				before = l.tabActive
			}
			switch {
			case before.Bg == style.Bg:
				add(piece{text: thin.Left, style: l.tabSeparator})
			case t.Active:
				// The shapes point away from the one in view, on both sides.
				add(piece{text: filled.Right, style: leading(style, before)})
			default:
				add(piece{text: filled.Left, style: leading(before, style)})
			}
		}
		name := " " + t.Name + " "
		if t.Doc.Modified() {
			name += "[+] "
		}
		span := tabSpan{x, x + text.Width(name), t.Doc}
		add(piece{text: name, style: style})
		l.tabs = append(l.tabs, span)
		if t.Active {
			active = span
		}
		if i == len(tabs)-1 && style.Bg != l.tabFill.Bg {
			add(piece{text: filled.Left, style: leading(style, l.tabFill)})
		}
	}

	// If they do not all fit, the one in view is in the middle, as far as the
	// ends allow.
	off := max(min((active.x0+active.x1-w)/2, x-w), 0)
	if active.x1-active.x0 > w {
		off = active.x0 // the beginning of the name says most
	}
	s.Fill(0, 0, w, 1, l.tabFill)
	at := -off
	for _, p := range pieces {
		s.Text(at, 0, w, p.text, p.style)
		at += text.Width(p.text) // also if it did not all fit
	}
	if off > 0 {
		s.Set(0, 0, "…", l.tabFill)
	}
	if x-off > w {
		s.Set(w-1, 0, "…", l.tabFill)
	}
	for i := range l.tabs {
		l.tabs[i].x0 -= off
		l.tabs[i].x1 -= off
	}
}

// tabAt returns the document of the tab at a column, or nil.
func (l *look) tabAt(x int) *editor.Document {
	for _, t := range l.tabs {
		if x >= t.x0 && x < t.x1 {
			return t.doc
		}
	}
	return nil
}
