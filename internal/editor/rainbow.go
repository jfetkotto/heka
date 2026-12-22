package editor

import (
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/syntax"
)

// Brackets returns the brackets of the code in a part of the text, with how deep each is. spans
// are what Highlights has for that part: one that counts as text or as a comment there is left out.
func (d *Document) Brackets(spans []syntax.Span, from, to int) []syntax.Bracket {
	s := &d.syntax
	if s.tree == nil || d.hex != nil || d.quick != nil || d.explorer != nil || from >= to {
		return nil
	}
	old, oldTo := from, to
	if !s.since.Empty() {
		if old, oldTo = s.since.OldPos(from), s.since.OldPos(to); oldTo-old > 4*(to-from)+(1<<16) {
			return nil // as for syntaxIn
		}
	}
	all := s.tree.Brackets(old, oldTo)
	if len(all) == 0 {
		return nil
	}
	text := make([]bool, to-from)
	for _, x := range spans {
		is := false
		for _, scope := range []string{"comment", "string", "markup"} {
			is = is || x.Scope == scope || strings.HasPrefix(x.Scope, scope+".")
		}
		for i := max(x.From, from); i < min(x.To, to); i++ {
			text[i-from] = is
		}
	}
	out := all[:0]
	for _, b := range all {
		if !s.since.Empty() {
			b.At = s.since.MapPos(b.At, edit.After)
		}
		// What was there can be gone since.
		if b.At >= from && b.At < to && !text[b.At-from] && strings.IndexByte("()[]{}", d.text.Byte(b.At)) >= 0 {
			out = append(out, b)
		}
	}
	return out
}
