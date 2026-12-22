package edit

// Changed calls f with where each revision that led to this one changed the text, the latest
// first, as long as f returns true. The places are in the text as it is now. Of a revision with
// several it is the one that the cursor was nearest to afterwards. added says that the place is
// the end of something that was put in, and not where something was taken out.
func (h *History) Changed(f func(at int, added bool) bool) {
	var since []ChangeSet // what came after the revision, the latest first
	for n := h.at; n != 0; n = h.rev(n).parent {
		r := h.rev(n)
		head, at, far, added := r.after.Primary().Head, 0, -1, false
		for c, to := range r.redo.Changes() {
			// What was typed ends where the cursor is, and what was deleted has no length.
			near := max(min(head, to+len(c.Text)), to)
			if away := max(near-head, head-near); far < 0 || away < far {
				at, far, added = near, away, near > to
			}
		}
		for i := len(since) - 1; i >= 0; i-- {
			side := After
			if added {
				side = Before // what comes after it is not a part of it
			}
			at = since[i].MapPos(at, side)
		}
		if far >= 0 && !f(at, added) {
			return
		}
		since = append(since, r.redo)
	}
}
