package editor

import (
	"unicode"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// charClass is what words are told apart by.
type charClass int

const (
	endOfLine charClass = iota
	space
	wordChar
	punctuation
)

func classify(c rune) charClass {
	switch {
	case c == '\n' || c == '\r':
		return endOfLine
	case unicode.IsSpace(c):
		return space
	case c == '_' || unicode.IsLetter(c) || unicode.IsDigit(c) || unicode.IsMark(c):
		return wordChar
	}
	return punctuation
}

// wordMotion is where a word motion stops.
type wordMotion struct {
	back bool
	// starts is set to stop before the first character of a word, in the
	// direction gone, and clear to stop after its last.
	starts bool
	// long takes a word to be anything between spaces.
	long bool
}

// moveWord returns the range that n word motions select from the block cursor
// of r. Only the last of the words is in it. At the end of the text there is
// nowhere to go, and r stays as it is.
func moveWord(t text.Rope, r edit.Range, m wordMotion, n int) edit.Range {
	w := &wordWalk{t: t, m: m, back: t.Back()}
	if _, size := w.ahead(r.Head); size == 0 {
		return r
	}
	at := r.Cursor(t)
	out := edit.Range{Anchor: at, Head: t.NextGrapheme(at)}
	if m.back {
		out = out.Flip()
	}
	for range n {
		next := w.step(out)
		if next == out {
			break
		}
		out = next
	}
	return out
}

// wordWalk reads a text in the direction of a word motion, so that the rules
// need to be written for one direction only. It reads no more than it passes,
// as the text can be large and a motion is made with every key press.
type wordWalk struct {
	t    text.Rope
	m    wordMotion
	back *text.Back
	// passed is the class of what was passed last, to get to a place.
	passed charClass
	to     int
}

// ahead returns the class of the character that comes after off in the direction
// gone, and how far to go to pass it, which is 0 at the end of the text.
func (w *wordWalk) ahead(off int) (charClass, int) {
	if w.m.back {
		from := w.back.Prev(off)
		return classAt(w.t, from, w.m.long), from - off
	}
	return classAt(w.t, off, w.m.long), w.t.NextGrapheme(off) - off
}

// behind returns the class of the character that was passed to get to off, and
// whether there is one.
func (w *wordWalk) behind(off int) (charClass, bool) {
	if w.m.back {
		return classAt(w.t, off, w.m.long), off < w.t.Len()
	}
	if off > 0 && off == w.to {
		return w.passed, true
	}
	return classAt(w.t, w.back.Prev(off), w.m.long), off > 0
}

// classAt returns the class of a grapheme, which its first character says: an emoji can have others
// that are like the accents of a letter. With long a word is all that is between spaces.
func classAt(t text.Rope, off int, long bool) charClass {
	c, _ := t.Rune(off)
	if class := classify(c); class != punctuation || !long {
		return class
	}
	return wordChar
}

// stop reports whether off is a place for the motion to end at: the edge of a
// word, or of a line.
func (w *wordWalk) stop(off int) bool {
	passed, ok := w.behind(off)
	next, size := w.ahead(off)
	return ok && size != 0 && w.between(passed, next)
}

// between is stop for a place between two characters, by their classes.
func (w *wordWalk) between(passed, next charClass) bool {
	if passed == next {
		return false
	}
	if w.m.starts {
		return next != space
	}
	return passed != space || next == endOfLine
}

// skipLineEnds returns the first place from off on that is not before a line
// ending. Words are looked for from there, so that empty lines are no stops.
func (w *wordWalk) skipLineEnds(off int) int {
	for {
		class, size := w.ahead(off)
		if size == 0 || class != endOfLine {
			return off
		}
		off += size
		w.passed, w.to = class, off
	}
}

// nextStop returns the nearest stop after off, or the end of the text.
func (w *wordWalk) nextStop(off int) int {
	class, size := w.ahead(off)
	for size != 0 {
		off += size
		w.passed, w.to = class, off
		if class, size = w.ahead(off); w.between(w.passed, class) {
			break
		}
	}
	return off
}

// step returns the range after one more motion.
func (w *wordWalk) step(r edit.Range) edit.Range {
	from := w.skipLineEnds(r.Head)
	if w.startsAfresh(from) {
		r.Anchor = from
	}
	r.Head = w.nextStop(from)
	return r
}

// startsAfresh reports whether a motion from off selects from there on, and
// leaves out what was selected before. It does not in the middle of a word, the
// first part of which is to stay selected.
func (w *wordWalk) startsAfresh(off int) bool {
	passed, ok := w.behind(off)
	if ok && passed == endOfLine {
		return true
	}
	_, size := w.ahead(off)
	return size != 0 && (!ok || w.stop(off))
}

// findChar returns the offset of the nth c after the grapheme at from, or
// before it. With till it is the place beside it that is nearer.
func findChar(t text.Rope, from int, c rune, back, till bool, n int) (int, bool) {
	at, sign := t.NextGrapheme(from), 1
	if back {
		at, sign = from, -1
	}
	ahead := func(at int) (rune, int) { // with "\r\n" as one, or a range could end inside of it
		c, size := t.Rune(at)
		if back {
			c, size = t.RuneBefore(at)
		}
		switch {
		case back && c == '\n':
			if before, n := t.RuneBefore(at - size); before == '\r' {
				size += n
			}
		case !back && c == '\r':
			if after, n := t.Rune(at + size); after == '\n' {
				c, size = after, size+n
			}
		}
		return c, size
	}
	if till {
		// Not the one right beside the cursor, or it would never move on.
		if _, size := ahead(at); size > 0 {
			at += sign * size
		}
	}
	for {
		got, size := ahead(at)
		if size == 0 {
			return 0, false
		}
		if got == c {
			if n--; n == 0 {
				break
			}
		}
		at += sign * size
	}
	_, size := ahead(at)
	switch {
	case back && till:
		return at, true
	case back:
		return at - size, true
	case till:
		return t.PrevGrapheme(at), true
	}
	return at, true
}

// blank reports whether a line has nothing but spaces.
func blank(t text.Rope, line int) bool {
	a, b := t.LineStart(line), t.LineEnd(line)
	return len(leadingSpace(t, a, b)) == b-a
}

// startsParagraph reports whether a line is the first of a paragraph, which is
// a run of lines that are not blank.
func startsParagraph(t text.Rope, line int) bool {
	return !blank(t, line) && (line == 0 || blank(t, line-1))
}

// nextParagraph returns the first line of the nth paragraph that begins after
// line. If there are not that many it is the line after the last, so that the
// motion goes to the end of the text.
func nextParagraph(t text.Rope, line, n int) int {
	for l := line + 1; l < t.Lines(); l++ {
		if startsParagraph(t, l) {
			if n--; n == 0 {
				return l
			}
		}
	}
	return t.Lines()
}

// prevParagraph returns the first line of the nth paragraph back that begins
// before line. The one that line is in counts, so that the motion goes to the
// start of it first. If there are not that many it is the first line of all.
func prevParagraph(t text.Rope, line, n int) int {
	for l := line - 1; l > 0; l-- {
		if startsParagraph(t, l) {
			if n--; n == 0 {
				return l
			}
		}
	}
	return 0
}

// lines returns the first and last line that a range is on. The end of a line
// that is selected does not bring in the next one.
func lines(t text.Rope, r edit.Range) (first, last int) {
	first = t.Line(r.From())
	if r.Empty() {
		return first, first
	}
	return first, t.Line(t.PrevGrapheme(r.To()))
}

// wholeLines returns the range from the start of a line to the end of
// another, its line ending included.
func wholeLines(t text.Rope, first, last int) edit.Range {
	return edit.Range{Anchor: t.LineStart(first), Head: t.LineStart(last + 1)}
}
