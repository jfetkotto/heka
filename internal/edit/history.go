package edit

import (
	"slices"
	"time"

	"github.com/jfetkotto/heka/internal/text"
)

// History is what has been done to a document, for undo and redo. The zero
// History is empty and counts as saved.
//
// It is a tree: a change made after undoing starts a new branch beside what
// was undone, so no state of the document is ever lost. Undo and Redo move
// along a branch. Earlier and Later go through all the states in the order
// they were made, from branch to branch where need be.
//
// Changes are gathered into revisions, each undone in one go. A revision
// stays open, and takes in every change that follows, until Checkpoint: so
// all that is typed in one visit to insert mode is undone together.
type History struct {
	// revs is in the order the revisions were made. A revision is known by
	// its number, which is one more than its index. 0 is the state before
	// them all, the root of the tree.
	revs  []revision
	first int // the child of the root that Redo goes to
	at    int // the revision in effect
	saved int // the one in effect when the document was saved
	open  bool
}

type revision struct {
	parent int
	child  int // the one that Redo goes to, or 0
	time   time.Time
	// redo is the change from the parent to this, and undo the one back.
	redo, undo    ChangeSet
	before, after Selection
}

// Transaction is a change together with the selection that goes with it.
type Transaction struct {
	Changes   ChangeSet
	Selection Selection // after the change
}

// rev returns revision n, which must not be 0.
func (h *History) rev(n int) *revision { return &h.revs[n-1] }

// child returns where the child that Redo goes to from revision n is kept.
func (h *History) child(n int) *int {
	if n == 0 {
		return &h.first
	}
	return &h.rev(n).child
}

// Record notes that c was made to old at the time now, and the selections
// before and after it.
func (h *History) Record(now time.Time, old text.Rope, c ChangeSet, before, after Selection) {
	if c.Empty() {
		if h.open {
			h.rev(h.at).after = after
		}
		return
	}
	undo := c.Invert(old)
	if h.open {
		r := h.rev(h.at)
		r.redo = r.redo.Compose(c)
		r.undo = undo.Compose(r.undo)
		r.after = after
		r.time = now
		return
	}
	h.revs = append(h.revs, revision{parent: h.at, time: now, redo: c, undo: undo, before: before, after: after})
	*h.child(h.at) = len(h.revs)
	h.at = len(h.revs)
	h.open = true
}

// Checkpoint closes the open revision: the next change starts a new one.
func (h *History) Checkpoint() { h.open = false }

// Undo steps back to the parent revision, and returns the change that does
// it. ok is false when there is nothing to undo.
func (h *History) Undo() (t Transaction, ok bool) {
	h.Checkpoint()
	if h.at == 0 {
		return Transaction{}, false
	}
	return h.up(), true
}

// Redo steps forward again along the branch last been on.
func (h *History) Redo() (t Transaction, ok bool) {
	h.Checkpoint()
	next := *h.child(h.at)
	if next == 0 {
		return Transaction{}, false
	}
	return h.down(next), true
}

// up moves to the parent. Redo will come back to where this was.
func (h *History) up() Transaction {
	r := h.rev(h.at)
	*h.child(r.parent) = h.at
	h.at = r.parent
	return Transaction{r.undo, r.before}
}

// down moves to a child of the revision in effect.
func (h *History) down(to int) Transaction {
	*h.child(h.at) = to
	h.at = to
	r := h.rev(to)
	return Transaction{r.redo, r.after}
}

// Earlier goes to the state n revisions before this one, in the order they
// were made, or to the first. ok is false if this is the first.
func (h *History) Earlier(n int) (t Transaction, ok bool) { return h.jump(max(h.at-n, 0)) }

// Later is the opposite of Earlier.
func (h *History) Later(n int) (t Transaction, ok bool) {
	return h.jump(h.at + min(n, len(h.revs)-h.at))
}

// EarlierBy goes to the state the document was in when it was d younger. The
// time is counted from when the state in effect was made, not from now, so
// that a pause does not count.
func (h *History) EarlierBy(d time.Duration) (t Transaction, ok bool) {
	if h.at == 0 {
		return h.jump(0)
	}
	return h.jump(h.atTime(h.rev(h.at).time.Add(-d)))
}

// LaterBy is the opposite of EarlierBy. There is no time for when the
// document was opened, so from there it counts from the first change.
func (h *History) LaterBy(d time.Duration) (t Transaction, ok bool) {
	if len(h.revs) == 0 {
		return h.jump(0)
	}
	return h.jump(max(h.at, h.atTime(h.rev(max(h.at, 1)).time.Add(d))))
}

// atTime returns the last revision made by t, or 0.
func (h *History) atTime(t time.Time) int {
	n := len(h.revs)
	for n > 0 && h.rev(n).time.After(t) {
		n--
	}
	return n
}

// jump goes to any revision, up to where the two branches meet and then down
// the other, and returns that as one change.
func (h *History) jump(to int) (t Transaction, ok bool) {
	h.Checkpoint()
	if to == h.at {
		return Transaction{}, false
	}
	// A parent is always older than its children, so the newer of two
	// revisions is never above the other.
	var path []int // the way down, last first
	meet, n := h.at, to
	for meet != n {
		if n > meet {
			path = append(path, n)
			n = h.rev(n).parent
		} else {
			meet = h.rev(meet).parent
		}
	}
	var steps []ChangeSet
	for h.at != meet {
		t = h.up()
		steps = append(steps, t.Changes)
	}
	for i := len(path) - 1; i >= 0; i-- {
		t = h.down(path[i])
		steps = append(steps, t.Changes)
	}
	t.Changes = composeAll(steps)
	return t, true
}

// composeAll returns the change that does all of them in order. Composing takes
// as long as both changes are large, so it is done in halves: adding one at a
// time to the rest would be slow for a long history.
func composeAll(all []ChangeSet) ChangeSet {
	if len(all) == 1 {
		return all[0]
	}
	half := len(all) / 2
	return composeAll(all[:half]).Compose(composeAll(all[half:]))
}

// MarkSaved notes that the document is on disk as it is now.
func (h *History) MarkSaved() {
	h.Checkpoint() // or later changes would join the revision that was saved
	h.saved = h.at
}

// Modified reports whether the document has changed from what was last saved.
// Going back to that state makes it unmodified again.
func (h *History) Modified() bool { return h.at != h.saved }

// Goto goes to revision n, as returned by At.
func (h *History) Goto(n int) (t Transaction, ok bool) {
	return h.jump(max(min(n, len(h.revs)), 0))
}

// GotoSaved goes to the state that was last saved.
func (h *History) GotoSaved() (t Transaction, ok bool) { return h.jump(h.saved) }

// At returns the number of the revision in effect, which stays the same as
// others are added.
func (h *History) At() int { return h.at }

// Within reports whether revision n has the change of another one in it.
func (h *History) Within(n, other int) bool {
	for n > other { // a revision is always made after its parent
		n = h.rev(n).parent
	}
	return n == other
}

// Saved returns the number of the revision that was last saved.
func (h *History) Saved() int { return h.saved }

// Revision is what there is to know of a revision from outside.
type Revision struct {
	Parent int
	Time   time.Time // when it was last added to
	// Removed and Added are what it replaced by what, at the first place that
	// it changed. Places is how many of those there are.
	Removed, Added string
	Places         int
}

// Revision returns revision n, from 1 to Len.
func (h *History) Revision(n int) Revision {
	r := h.rev(n)
	out := Revision{Parent: r.parent, Time: r.time}
	for c := range r.redo.Changes() {
		if out.Places == 0 {
			out.Added = c.Text
		}
		out.Places++
	}
	for c := range r.undo.Changes() {
		out.Removed = c.Text
		break
	}
	return out
}

// To returns what Goto would, without going there.
func (h *History) To(n int) (t Transaction, ok bool) {
	s := h.Snapshot()
	return s.Goto(n)
}

// Len returns the number of revisions.
func (h *History) Len() int { return len(h.revs) }

// Snapshot returns a copy that later changes to h do not affect.
func (h *History) Snapshot() History {
	s := *h
	s.revs = slices.Clone(h.revs)
	s.open = false
	return s
}
