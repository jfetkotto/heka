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
	// Graphemes can only be found going forwards, so go back to a place that
	// is certain to be a boundary.
	at := off - 1
	for at > 0 && !r.surelyBoundary(at) {
		at--
	}
	for {
		next := r.NextGrapheme(at)
		if next >= off {
			return at
		}
		at = next
	}
}

// surelyBoundary reports whether off is after a newline, or between two ASCII
// characters other than inside "\r\n". Every such place is a grapheme boundary.
func (r Rope) surelyBoundary(off int) bool {
	a, b := r.Byte(off-1), r.Byte(off)
	return a == '\n' || a < utf8.RuneSelf && b < utf8.RuneSelf && (a != '\r' || b != '\n')
}
