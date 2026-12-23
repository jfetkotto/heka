package editor

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// slowPairAround and those below find a pair one character at a time, to compare with.
func slowPairAround(t text.Rope, r edit.Range, c rune, n int) (edit.Range, bool) {
	if c != 'm' {
		a, b := pairOf(c)
		if a != b {
			return slowBracketsAround(t, r, a, b, n)
		}
		return slowQuotesAround(t, r, c)
	}
	var all []edit.Range
	for _, c := range "([{" {
		for i := range n {
			if p, ok := slowBracketsAround(t, r, c, brackets[c], i+1); ok {
				all = append(all, p)
			}
		}
	}
	for _, c := range quotes {
		if p, ok := slowQuotesAround(t, r, c); ok && t.Line(p.From()) == t.Line(p.To()) {
			all = append(all, p)
		}
	}
	if len(all) < n {
		return edit.Range{}, false
	}
	slices.SortFunc(all, func(a, b edit.Range) int { return cmp.Compare(a.Len(), b.Len()) })
	return all[n-1], true
}

func slowBracketsAround(t text.Rope, r edit.Range, opening, closing rune, n int) (edit.Range, bool) {
	from, to := r.From(), r.To()
	// With only a bracket selected, it is its pair that is meant.
	if t.NextGrapheme(from) >= to && from < t.Len() {
		switch c, _ := t.Rune(from); c {
		case opening:
			from, to = t.NextGrapheme(from), t.NextGrapheme(from)
		case closing:
			to = from
		}
	}
	depth, at := n, from
	for depth > 0 {
		if at == 0 || from-at > maxPair {
			return edit.Range{}, false
		}
		c, size := t.RuneBefore(at)
		at -= size
		switch c {
		case opening:
			depth--
		case closing:
			depth++
		}
	}
	start := at
	// From the start of the pair, so as to get the end that goes with it even
	// if brackets do not balance in r.
	depth = 0
	for at < t.Len() && at-to < maxPair {
		c, size := t.Rune(at)
		at += size
		switch c {
		case opening:
			depth++
		case closing:
			depth--
		}
		if depth == 0 {
			return edit.Range{Anchor: start, Head: at}, at >= to
		}
	}
	return edit.Range{}, false
}

func slowQuotesAround(t text.Rope, r edit.Range, quote rune) (edit.Range, bool) {
	line := t.Line(r.From())
	start, end := t.LineStart(line), t.LineEnd(line)
	open, escaped, seen := -1, false, false
	for at := start; at < end; {
		c, size := t.Rune(at)
		switch {
		case escaped:
			escaped = false
		case c == '\\':
			escaped = open >= 0
		case c != quote:
		case open < 0:
			open, seen = at, true
		default:
			if open <= r.From() && at+size >= r.To() {
				return edit.Range{Anchor: open, Head: at + size}, true
			}
			open = -1
		}
		at += size
	}
	if seen && open < 0 {
		return edit.Range{}, false // all are closed, so r is between two
	}
	from, to := r.From(), r.To()
	for {
		if from == 0 || r.From()-from > maxPair {
			return edit.Range{}, false
		}
		c, size := t.RuneBefore(from)
		if from -= size; c == quote {
			break
		}
	}
	for to < t.Len() && to-r.To() < maxPair {
		c, size := t.Rune(to)
		if to += size; c == quote {
			return edit.Range{Anchor: from, Head: to}, true
		}
	}
	return edit.Range{}, false
}

// The pairs are the same as when each character is looked at, for one range and for several.
func TestPairsAround(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	kinds := []rune("([{<)m\"'`«漢é")
	for range 4000 {
		s := pieces(r, r.IntN(60), "(", ")", "(", ")", "[", "]", "{", "}", "<", ">", "\"", "'", "\\", "\n", "a", "é", "e\u0301", "\u0301", "\xff", "漢",
			"«", "»", "§", "\xc2", "\xab", "漣", "\xe6\xbc", "ã")
		if r.IntN(3) == 0 {
			s = strings.Repeat("(x)", r.IntN(2000)) + s + strings.Repeat("[\"y\"]", r.IntN(1000)) // in several chunks
		}
		e := newTest(t, "#[x|]#")
		tx := text.New(s)
		e.view.doc.text = tx
		var ranges []edit.Range
		for range 1 + r.IntN(4) {
			at := tx.PrevGrapheme(tx.NextGrapheme(r.IntN(len(s) + 1)))
			ranges = append(ranges, edit.Range{Anchor: at, Head: tx.NextGrapheme(min(at+r.IntN(5), len(s)))})
		}
		e.setSelection(e.view, edit.Select(0, ranges...))
		c, n := kinds[r.IntN(len(kinds))], 1+r.IntN(3)
		pairs := e.pairs()
		for _, x := range e.view.sel.Ranges() {
			got, ok := pairs.around(x, c, n)
			want, wantOK := slowPairAround(tx, x, c, n)
			if ok != wantOK || ok && got != want {
				t.Fatalf("%d of %q around %v in %.200q: %v %v, want %v %v", n, c, x, s, got, ok, want, wantOK)
			}
		}
	}
}

func BenchmarkPairsAround(b *testing.B) {
	line := "x = 1 + 2 * 3; "
	e := newTest(b, "#[x|]#")
	e.view.doc.text = text.New(strings.Repeat(line+"\n", 1<<16))
	var ranges []edit.Range
	for i := range 1000 {
		ranges = append(ranges, edit.Point(1<<19+i*len(line)))
	}
	for name, n := range map[string]int{"one": 1, "many": len(ranges)} {
		b.Run(name, func(b *testing.B) {
			e.setSelection(e.view, edit.Select(0, ranges[:n]...))
			for b.Loop() {
				pairs := e.pairs()
				for _, r := range e.view.sel.Ranges() {
					pairs.around(r, 'm', 1)
				}
			}
		})
	}
	b.Run("slow", func(b *testing.B) {
		for b.Loop() {
			slowPairAround(e.view.doc.text, ranges[0], 'm', 1)
		}
	})
}
