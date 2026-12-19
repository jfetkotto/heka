package edit

import (
	"slices"

	"github.com/jfetkotto/heka/internal/text"
)

// History is what has been done to a document, for undo and redo. The zero
// History is empty and counts as saved.
//
// Changes are gathered into revisions, each undone in one go. A revision
// stays open, and takes in every change that follows, until Checkpoint: so
// all that is typed in one visit to insert mode is undone together.
type History struct {
	revs   []revision
	at     int // how many of revs are in effect
	open   bool
	lastID int
	saved  int // the ID in effect when the document was saved
}

type revision struct {
	id            int
	redo, undo    ChangeSet
	before, after Selection
}

// Transaction is a change together with the selection that goes with it.
type Transaction struct {
	Changes   ChangeSet
	Selection Selection // after the change
}

// Record notes that c was made to old, and the selections before and after
// it. What had been undone can no longer be redone.
func (h *History) Record(old text.Rope, c ChangeSet, before, after Selection) {
	if c.Empty() {
		if h.open {
			h.revs[h.at-1].after = after
		}
		return
	}
	undo := c.Invert(old)
	if h.open {
		r := &h.revs[h.at-1]
		r.redo = r.redo.Compose(c)
		r.undo = undo.Compose(r.undo)
		r.after = after
		return
	}
	h.lastID++
	h.revs = append(slices.Delete(h.revs, h.at, len(h.revs)), revision{h.lastID, c, undo, before, after})
	h.at++
	h.open = true
}

// Checkpoint closes the open revision: the next change starts a new one.
func (h *History) Checkpoint() { h.open = false }

// Undo steps back one revision, and returns the change that does it. ok is
// false when there is nothing to undo.
func (h *History) Undo() (t Transaction, ok bool) {
	h.Checkpoint()
	if h.at == 0 {
		return Transaction{}, false
	}
	h.at--
	return Transaction{h.revs[h.at].undo, h.revs[h.at].before}, true
}

// Redo steps forward one revision that was undone.
func (h *History) Redo() (t Transaction, ok bool) {
	h.Checkpoint()
	if h.at == len(h.revs) {
		return Transaction{}, false
	}
	h.at++
	return Transaction{h.revs[h.at-1].redo, h.revs[h.at-1].after}, true
}

// MarkSaved notes that the document is on disk as it is now.
func (h *History) MarkSaved() {
	h.Checkpoint() // or later changes would join the revision that was saved
	h.saved = h.current()
}

// Modified reports whether the document differs from what was last saved.
// Undoing back to that point makes it unmodified again.
func (h *History) Modified() bool { return h.current() != h.saved }

// current returns the ID of the revision in effect, or 0 before the first.
func (h *History) current() int {
	if h.at == 0 {
		return 0
	}
	return h.revs[h.at-1].id
}
