// Package edit describes selections of a text and changes to it, as values
// that are independent of any document.
package edit

import "github.com/jfetkotto/heka/internal/text"

// Range is the text between two offsets. Anchor is the end that stays put
// when a motion extends the range, Head the one that moves, and either can
// come first.
//
// The offsets are between characters, so the block cursor a user sees is the
// grapheme just inside the head: see Cursor.
type Range struct {
	Anchor, Head int
}

// Point returns the empty range at off.
func Point(off int) Range { return Range{off, off} }

// From returns the offset the range starts at.
func (r Range) From() int { return min(r.Anchor, r.Head) }

// To returns the offset the range ends before.
func (r Range) To() int { return max(r.Anchor, r.Head) }

// Len returns the length in bytes.
func (r Range) Len() int { return r.To() - r.From() }

// Empty reports whether the range holds no text.
func (r Range) Empty() bool { return r.Anchor == r.Head }

// Backward reports whether the head is before the anchor.
func (r Range) Backward() bool { return r.Head < r.Anchor }

// Flip swaps the anchor and the head.
func (r Range) Flip() Range { return Range{r.Head, r.Anchor} }

// overlaps reports whether two ranges have to become one. Ranges that only
// touch stay apart, so that neighbouring words can each be selected, but two
// that begin at the same place do not, even if one is empty: their cursors
// could not be told apart.
func (r Range) overlaps(o Range) bool {
	return r.From() == o.From() || r.surrounds(o.From()) || o.surrounds(r.From())
}

// surrounds reports whether off is inside the range and at neither end of it.
func (r Range) surrounds(off int) bool { return r.From() < off && off < r.To() }

// Cover returns the smallest range with both in it. It is backward only if
// neither of the two is forward.
func (r Range) Cover(o Range) Range {
	all := Range{Anchor: min(r.From(), o.From()), Head: max(r.To(), o.To())}
	if r.Head > r.Anchor || o.Head > o.Anchor {
		return all
	}
	return all.Flip()
}

// Cursor returns the offset of the grapheme that the block cursor is on. It is
// the last one in a forward range, as the cursor is drawn on text that is
// selected and not on what comes after it.
func (r Range) Cursor(t text.Rope) int {
	if r.Head > r.Anchor {
		return t.PrevGrapheme(r.Head)
	}
	return r.Head
}

// MoveCursor returns the range after the block cursor goes to the grapheme at
// off. To extend is to keep the grapheme at the anchor selected, on whichever
// side of it the cursor ends up, so the anchor moves to its other side when the
// cursor passes it.
func (r Range) MoveCursor(t text.Rope, off int, extend bool) Range {
	if !extend {
		return Point(off)
	}
	held := r.held(t)
	if off < r.Anchor {
		return Range{Anchor: held.To(), Head: off}
	}
	return Range{Anchor: held.From(), Head: t.NextGrapheme(off)}
}

// held returns the grapheme just inside the anchor, the one that stays selected
// when the range is extended.
func (r Range) held(t text.Rope) Range {
	if r.Backward() {
		return Range{Anchor: t.PrevGrapheme(r.Anchor), Head: r.Anchor}
	}
	return Range{Anchor: r.Anchor, Head: t.NextGrapheme(r.Anchor)}
}

// Block returns the range with the grapheme under the block cursor in it, for
// what acts on the text that a user sees marked. That makes a difference to an
// empty range only, which stays empty at the end of the text.
func (r Range) Block(t text.Rope) Range {
	if r.Empty() {
		r.Head = t.NextGrapheme(r.Head)
	}
	return r
}
