package editor

import "github.com/jfetkotto/heka/internal/edit"

// beforePrompt is a selection to go back to when a prompt is done with. A document can change while
// something is typed there, as when it is read again from the disk, and this moves with it.
type beforePrompt struct {
	view    *View
	doc     *Document
	version int
	sel     edit.Selection
}

func hold(v *View) *beforePrompt { return &beforePrompt{v, v.doc, v.doc.version, v.sel} }

// change keeps it on what it is on.
func (h *beforePrompt) change(d *Document, f func(edit.Selection) edit.Selection) {
	if h != nil && h.doc == d {
		h.sel = f(h.sel)
	}
}

// back selects it again. It returns false if the view shows something else by now.
func (h *beforePrompt) back(e *Editor) bool {
	if h.view.doc != h.doc {
		return false
	}
	// The lists that heka makes by itself get a new text without any change to go by.
	end := h.doc.text.Len()
	h.sel = h.sel.Transform(func(r edit.Range) edit.Range {
		return edit.Range{Anchor: min(r.Anchor, end), Head: min(r.Head, end)}
	})
	e.setSelection(h.view, h.sel)
	return true
}

// same reports whether the text is still as it was.
func (h *beforePrompt) same() bool { return h.view.doc == h.doc && h.doc.version == h.version }
