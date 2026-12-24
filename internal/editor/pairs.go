package editor

import (
	"strings"
	"unicode"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// pairQuotes returns the quotes that are typed in twos in the document. Not
// every language has all of them: in SystemVerilog, ' starts a literal.
func (d *Document) pairQuotes() string {
	if l := d.syntax.lang; l != nil {
		return l.Quotes()
	}
	return `"`
}

// typePair puts a character in at each cursor, with its partner after it if
// it opens a pair. One that closes a pair goes over the one that is there
// already. It reports whether it did all this, or the character is none of
// these.
func (e *Editor) typePair(s string) bool {
	if !e.options.AutoPairs {
		return false
	}
	c := []rune(s)[0]
	opening, closing := pairOf(c)
	d := e.view.doc
	if len(s) != 1 || c == '<' || c == '>' || opening == closing && !strings.ContainsRune(d.pairQuotes(), c) {
		return false
	}
	t := d.text
	e.change(func(_ int, r edit.Range) (edit.Change, func(int) edit.Range) {
		next, _ := t.Rune(r.Head)
		switch {
		case c == closing && next == c && !escaped(t, r.Head, c):
			return edit.Change{From: r.Head, To: r.Head}, func(at int) edit.Range { return headAt(r, at, at+1, 0) }
		case c == opening && startsPair(t, r.Head, c):
			return edit.Change{From: r.Head, To: r.Head, Text: s + string(closing)}, func(at int) edit.Range {
				return headAt(r, at, at+1, 2)
			}
		}
		return insertAt(r, r.Head, s)
	})
	return true
}

// headAt returns r with its head, which a change has moved to at, at to. n is
// how much was put in there.
func headAt(r edit.Range, at, to, n int) edit.Range {
	switch {
	case r.Empty():
		return edit.Point(to)
	case r.Backward():
		return edit.Range{Anchor: max(at+n+r.Len(), to), Head: to}
	}
	return edit.Range{Anchor: at - r.Len(), Head: to}
}

// escaped reports whether a character typed at an offset is not to mean what it does, as there is
// a backslash before it. Two of those are one that is meant, so that a quote after them ends the
// text. A bracket after two is most likely for a pattern to find, as in "\\(".
func escaped(t text.Rope, at int, c rune) bool {
	n := 0
	for b, size := t.RuneBefore(at); b == '\\'; b, size = t.RuneBefore(at) {
		n, at = n+1, at-size
	}
	if a, b := pairOf(c); a != b {
		return n > 0
	}
	return n%2 == 1
}

// startsPair reports whether a character typed at an offset is to get its
// partner: not if it goes in front of something, which it is then most likely
// put around by hand, and not if it is a quote that ends a text.
func startsPair(t text.Rope, at int, c rune) bool {
	next, size := t.Rune(at)
	if size > 0 && !unicode.IsSpace(next) && !strings.ContainsRune(")]},;:.", next) || escaped(t, at, c) {
		return false
	}
	if a, b := pairOf(c); a != b {
		return true
	}
	before, _ := t.RuneBefore(at)
	line := t.Text(t.LineStart(t.Line(at)), at)
	return before != c && classify(before) != wordChar && strings.Count(line, string(c))%2 == 0
}

// emptyPair reports whether an offset is between two characters that typing
// the first has put there.
func (e *Editor) emptyPair(t text.Rope, at int) bool {
	before, _ := t.RuneBefore(at)
	after, size := t.Rune(at)
	if !e.options.AutoPairs || size == 0 || before == '<' {
		return false
	}
	if before == after {
		return strings.ContainsRune(e.view.doc.pairQuotes(), before)
	}
	closing, ok := brackets[before] // or a NUL would be the partner of all that has none
	return ok && closing == after
}
