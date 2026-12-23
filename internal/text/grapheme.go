package text

import (
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
	"github.com/clipperhouse/uax29/v2/graphemes"
)

// Width returns how many terminal cells s takes. A tab's width depends on
// where it is, so callers deal with tabs themselves.
func Width(s string) int { return displaywidth.String(s) }

// graphemeWindow is how much text is first looked at to find the end of a
// grapheme. Nearly all are far shorter; a longer one is looked at again.
const graphemeWindow = 64

// NextGrapheme returns the end of the grapheme that starts at off, or the end
// of the text. A byte that is not UTF-8 is a grapheme of its own.
func (r Rope) NextGrapheme(off int) int {
	if off >= r.Len() {
		return r.Len()
	}
	// Two ASCII characters are always apart, except "\r\n".
	if s, start := r.Chunk(off); off-start+1 < len(s) {
		a, b := s[off-start], s[off-start+1]
		if a < utf8.RuneSelf && b < utf8.RuneSelf && (a != '\r' || b != '\n') {
			return off + 1
		}
	}
	for window := graphemeWindow; ; window *= 2 {
		end := min(off+window, r.Len())
		s := r.Text(off, end)
		valid := validPrefix(s)
		if valid == 0 {
			return off + 1
		}
		n := len(graphemes.FromString(s[:valid]).First())
		// One that reaches the end of the valid text ends there only if more
		// text could not continue it: at the end of the rope, or at a byte
		// that is not UTF-8 rather than a character the window cut in two.
		if n < valid || end == r.Len() || len(s)-valid >= utf8.UTFMax {
			return off + n
		}
	}
}

// validPrefix returns the length of the valid UTF-8 that s starts with. The
// grapheme library must not see anything else: it takes a cut-off character
// and all the text after it as one grapheme.
func validPrefix(s string) int {
	for i := 0; i < len(s); {
		c, n := utf8.DecodeRuneInString(s[i:])
		if c == utf8.RuneError && n == 1 {
			return i
		}
		i += n
	}
	return len(s)
}

// PrevGrapheme returns the start of the grapheme that ends at off, or 0.
func (r Rope) PrevGrapheme(off int) int {
	r.check(off, off)
	if off == 0 {
		return 0
	}
	at := r.boundaryBefore(off)
	for {
		next := r.NextGrapheme(at)
		if next >= off {
			return at
		}
		at = next
	}
}

// boundaryBefore returns a place before off that is certain to be between two graphemes, or 0.
// They can only be found going forwards, from there.
func (r Rope) boundaryBefore(off int) int {
	s, start := r.Chunk(off - 1)
	c, size := utf8.DecodeLastRuneInString(s[:off-start])
	at := off - size
	for at > 0 {
		if at == start {
			s, start = r.Chunk(at - 1)
		}
		before, size := utf8.DecodeLastRuneInString(s[:at-start])
		if before == '\n' || Apart(before, c) {
			break
		}
		c, at = before, at-size
	}
	return at
}

// Back goes back over the graphemes of a text. PrevGrapheme can have to go a long way for each, as
// to the first of a row of emoji. This remembers those that it came by.
type Back struct {
	t      Rope
	starts []int // of the graphemes before end, each next to the one before it
	end    int
}

// Back returns one, which can begin anywhere.
func (r Rope) Back() *Back { return &Back{t: r} }

// Prev is PrevGrapheme.
func (b *Back) Prev(off int) int {
	b.t.check(off, off)
	if off == 0 {
		return 0
	}
	if off > b.end {
		b.starts = b.starts[:0]
	}
	n := len(b.starts)
	for n > 0 && b.starts[n-1] >= off {
		n--
	}
	b.starts, b.end = b.starts[:n], off
	if n == 0 {
		for at := b.t.boundaryBefore(off); at < off; at = b.t.NextGrapheme(at) {
			b.starts = append(b.starts, at)
		}
	}
	return b.starts[len(b.starts)-1]
}

// Apart reports whether two characters that come one after the other are certain to be in
// different graphemes. It does not know of all that are, but of most in texts.
func Apart(a, b rune) bool { return plain(a) && plain(b) && (a != '\r' || b != '\n') }

// plain reports whether a character neither joins what is before it nor what is after it, but
// for those that are only there to join others.
func plain(c rune) bool {
	switch {
	case c < utf8.RuneSelf:
		return true
	case c < 0x3000:
		return c >= 0xc0 && c < 0x300 || // Latin
			c >= 0x370 && c < 0x483 || c >= 0x48a && c < 0x530 || // Greek and Cyrillic
			c >= 0x621 && c < 0x64b // Arabic
	case c < 0xac00:
		return c < 0x302a || c >= 0x3041 && c < 0x3097 || c >= 0x30a0 && c < 0x3100 || // kana
			c >= 0x3400 && c < 0x4dc0 || c >= 0x4e00 && c < 0xa000 // Han
	}
	// Hangul that is written as whole syllables, and what is as wide as those.
	return c < 0xd7a4 || c >= 0xff01 && c < 0xff61
}
