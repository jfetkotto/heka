package editor

import (
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/term"
)

const wheelLines = 3

// pressed ends what goes with the place that the cursor was at, as a click leads to another: the
// box there, and what a server was asked about it.
func (e *Editor) pressed() {
	e.hover = nil
	e.stopAsking()
}

// HandleMouse does what something done with the mouse does. The place is on
// the same screen that Resize is about.
func (e *Editor) HandleMouse(m term.MouseEvent) {
	e.inputs++
	if h := e.hover; h != nil {
		switch m.Action {
		case term.WheelUp:
			h.scroll(-1)
			return
		case term.WheelDown:
			h.scroll(1)
			return
		}
	}
	if m.Action == term.MousePress {
		e.pressed()
	}
	if e.picker != nil {
		switch m.Action {
		case term.WheelUp:
			e.picker.move(-1)
		case term.WheelDown:
			e.picker.move(1)
		}
		e.settlePicker()
		return
	}
	if e.prompt != nil {
		return // what it is about must not change under it
	}
	v := e.viewAt(m.X, m.Y)
	switch m.Action {
	case term.WheelUp, term.WheelDown:
		// Scrolls what is under the mouse, which need not have the keys.
		if v == nil {
			return
		}
		lines := wheelLines
		if m.Action == term.WheelUp {
			lines = -lines
		}
		e.wheel(v, lines)
	case term.MousePress:
		e.dragging = false
		if v == nil || m.Button != term.LeftButton || m.Y >= v.Y+v.height {
			if v != nil && m.Button == term.LeftButton {
				e.leaveKeys()
				e.focus(v) // by its status line, or the keys below the tree
			}
			break
		}
		e.leaveKeys()
		here := e.view == v
		e.focus(v)
		at := v.offsetAt(m.X, m.Y)
		if v.isExplorer() {
			e.clickRow(v.doc.text.Line(at), here)
			break
		}
		v.doc.history.Checkpoint()
		line := v.doc.text.Line(at)
		if row, x := v.at(v.doc.text.LineEnd(line)); v.Hidden(line) > 0 && m.Y-v.Y == row && m.X-v.X-v.Gutter > x {
			e.setSelection(v, edit.Select(0, edit.Point(at)))
			e.openFold(false) // by what says how much is in it
			break
		}
		if m.Mod == term.Alt {
			e.setSelection(v, v.sel.Add(edit.Point(at)))
		} else {
			e.setSelection(v, edit.Select(0, edit.Point(at)))
		}
		e.dragging = true
	case term.MouseDrag:
		if !e.dragging || m.Button != term.LeftButton {
			return
		}
		v = e.view // also when the mouse has left it
		at := v.offsetAt(m.X, m.Y)
		i := 0
		e.setSelection(v, v.sel.Transform(func(r edit.Range) edit.Range {
			if i++; i-1 == v.sel.PrimaryIndex() {
				if e.mode == Insert {
					return edit.Range{Anchor: r.Anchor, Head: at}
				}
				return r.Block(v.doc.text).MoveCursor(v.doc.text, at, true)
			}
			return r
		}))
	case term.MouseRelease:
		e.dragging = false
		return
	}
	e.settle()
}

// leaveKeys forgets a command that was typed in part.
func (e *Editor) leaveKeys() {
	e.clearStatus()
	e.onChar, e.labels, e.charHints, e.node, e.pending, e.count = nil, nil, nil, nil, nil, 0
}

// wheel scrolls a view, whether or not it is the one keys go to.
func (e *Editor) wheel(v *View, lines int) {
	focused, mode := e.view, e.mode
	if c := v.compared; c != nil && c == focused.compared {
		v = focused // which the other follows
	} else if c != nil {
		c.leader = v
	}
	e.view = v
	if v != focused {
		e.mode = Normal
	}
	e.scroll(v, lines)
	e.view, e.mode = focused, mode
}

// offsetAt returns the start of the character shown at a place on the screen,
// or of the nearest one there is.
func (v *View) offsetAt(x, y int) int {
	t := v.doc.text
	if v.wrapped() {
		p, _ := v.move(v.first(), max(y-v.Y, 0))
		if last := v.head(lastLine(t)); p.line > last {
			p = rowPlace{last, len(v.rowsOf(last)) - 1}
		}
		return v.offsetIn(p, max(x-v.X-v.Gutter, 0))
	}
	line := v.head(max(min(v.LineAt(y-v.Y), lastLine(t)), 0))
	return v.doc.atShownColumn(line, max(x-v.X-v.Gutter, 0)+v.left)
}
