package editor

import "github.com/jfetkotto/heka/internal/edit"

// matched is the pattern of the last search, for all its matches to be marked. It is not the
// one in the register, which outlives the marks and can come from an earlier session.
type matched struct {
	pattern string
	re      *matcher // or nil if there is nothing to mark
}

// markMatches has the matches of a pattern marked, or none if it is empty or wrong.
func (e *Editor) markMatches(pattern string) {
	if e.matched.pattern == pattern {
		return
	}
	e.matched = matched{}
	if pattern == "" || !e.options.SearchHighlights {
		return
	}
	if re, err := newMatcher(pattern); err == nil {
		e.matched = matched{pattern, re}
	}
}

// Matches returns where a part of a document has what was searched for last, until esc is
// pressed. The part is to be of whole lines, unless they are very long.
func (e *Editor) Matches(d *Document, from, to int) (out []edit.Range) {
	if e.matched.re == nil || d.hex != nil || from >= to { // the bytes of a dump are not its text
		return nil
	}
	for _, m := range e.matched.re.all(d.text.Text(from, to), -1) {
		if m[0] < m[1] {
			out = append(out, edit.Range{Anchor: from + m[0], Head: from + m[1]})
		}
	}
	return out
}
