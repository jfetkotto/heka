package editor

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// maxPair is how far a bracket is looked for, to either side.
const maxPair = 1 << 20

// pairFinder finds the pairs around ranges of one text. It goes by bytes: brackets are ASCII,
// and none of those is a part of another character. A quote can be any character that is
// typed, and is looked for by the first of its bytes.
type pairFinder struct {
	t text.Rope
	// many is set if there are several ranges. Then what there is around all of them, from
	// one offset to another, is read once, and not for each.
	many     bool
	from, to int
	nested   map[byte]*nesting // by what opens
	quoted   map[rune]*quotedLine
	marks    map[rune][]int // where each quote is
}

// pairs returns what finds pairs around the ranges of the view.
func (e *Editor) pairs() *pairFinder {
	t, ranges := e.view.doc.text, e.view.sel.Ranges()
	return &pairFinder{
		t: t, many: len(ranges) > 1, nested: map[byte]*nesting{}, quoted: map[rune]*quotedLine{}, marks: map[rune][]int{},
		from: max(ranges[0].From()-maxPair-1, 0), to: min(ranges[len(ranges)-1].To()+maxPair+1, t.Len()),
	}
}

// around returns the nth smallest pair of a character that has r in it,
// with both of its ends. For 'm' it is any pair, but not that of < and >, as
// they mostly stand for something else.
func (p *pairFinder) around(r edit.Range, c rune, n int) (edit.Range, bool) {
	if c != 'm' {
		a, b := pairOf(c)
		if a == b {
			return p.quotes(r, c)
		}
		if all, to := p.brackets(r, byte(a), byte(b), n); len(all) == n {
			return all[n-1], all[n-1].To() >= to
		}
		return edit.Range{}, false
	}
	var all []edit.Range
	for _, c := range "([{" {
		inner, to := p.brackets(r, byte(c), byte(brackets[c]), n)
		for _, found := range inner {
			if found.To() >= to { // or it ends in the middle of r
				all = append(all, found)
			}
		}
	}
	for _, c := range quotes {
		if found, ok := p.quotes(r, c); ok && p.t.Line(found.From()) == p.t.Line(found.To()) {
			all = append(all, found)
		}
	}
	if len(all) < n {
		return edit.Range{}, false
	}
	slices.SortFunc(all, func(a, b edit.Range) int { return cmp.Compare(a.Len(), b.Len()) })
	return all[n-1], true
}

// back calls f for the bytes before an offset, from the last to the first, until it returns
// false.
func back(t text.Rope, at, limit int, f func(at int, c byte) bool) {
	for at > limit {
		s, start := t.Chunk(at - 1)
		for i := at - start - 1; i >= 0 && start+i >= limit; i-- {
			if !f(start+i, s[i]) {
				return
			}
		}
		at = start
	}
}

// forth does that for those from an offset on.
func forth(t text.Rope, at, limit int, f func(at int, c byte) bool) {
	if at >= limit {
		return
	}
	for s := range t.Chunks(at, limit) {
		for i := range len(s) {
			if !f(at+i, s[i]) {
				return
			}
		}
		at += len(s)
	}
}

// brackets returns the pairs of two brackets that open before r, the smallest first, up to n.
// They end after its start, but only those that end no earlier than to are around it.
func (p *pairFinder) brackets(r edit.Range, opening, closing byte, n int) (out []edit.Range, to int) {
	t, from := p.t, r.From()
	to = r.To()
	// With only a bracket selected, it is its pair that is meant.
	if from < t.Len() && t.NextGrapheme(from) >= to {
		switch t.Byte(from) {
		case opening:
			from++
			to = from
		case closing:
			to = from
		}
	}
	if p.many {
		return p.nesting(opening, closing).around(from, to, n), to
	}
	var starts []int
	depth := 0 // of what closes in between
	back(t, from, max(from-maxPair-1, 0), func(at int, c byte) bool {
		switch c {
		case closing:
			depth++
		case opening:
			if depth > 0 {
				depth--
			} else {
				starts = append(starts, at)
			}
		}
		return len(starts) < n
	})
	if len(starts) == 0 {
		return nil, to
	}
	// What is not balanced in r counts too, to get the end that goes with each start.
	depth = 0
	forth(t, from, min(to+maxPair, t.Len()), func(at int, c byte) bool {
		switch c {
		case opening:
			depth++
		case closing:
			if depth > 0 {
				depth--
			} else {
				out = append(out, edit.Range{Anchor: starts[len(out)], Head: at + 1})
			}
		}
		return len(out) < len(starts)
	})
	return out, to
}

// nesting is how the brackets of a kind are in each other.
type nesting struct {
	at  []int // where each is, in order
	in  []int // the innermost pair that is open after it, as the index of what opens it, or -1
	end []int // for one that opens, the end of its pair, or -1
}

func (p *pairFinder) nesting(opening, closing byte) *nesting {
	if x := p.nested[opening]; x != nil {
		return x
	}
	x := &nesting{}
	open := -1
	forth(p.t, p.from, p.to, func(at int, c byte) bool {
		if c != opening && c != closing {
			return true
		}
		i := len(x.at)
		x.at, x.end = append(x.at, at), append(x.end, -1)
		if c == opening {
			// Until it is closed, end has what it is in.
			x.end[i], open = -2-open, i
		} else if open >= 0 {
			outer := -2 - x.end[open]
			x.end[open], open = at+1, outer
		}
		x.in = append(x.in, open)
		return true
	})
	for i, end := range x.end {
		if end < 0 {
			x.end[i] = -1
		}
	}
	p.nested[opening] = x
	return x
}

func (x *nesting) around(from, to, n int) []edit.Range {
	var out []edit.Range
	i := sort.SearchInts(x.at, from) - 1 // the last before it
	if i >= 0 {
		i = x.in[i]
	}
	for ; i >= 0 && len(out) < n && from-x.at[i] <= maxPair+1; i = x.outer(i) {
		if x.end[i] < 0 || x.end[i] > to+maxPair {
			break // and none that it is in ends before
		}
		out = append(out, edit.Range{Anchor: x.at[i], Head: x.end[i]})
	}
	return out
}

// outer returns the pair that another is in: what was open before that.
func (x *nesting) outer(i int) int {
	if i == 0 {
		return -1
	}
	return x.in[i-1]
}

// quotedLine is what is quoted in a line.
type quotedLine struct {
	line   int
	pairs  []edit.Range
	closed bool // whether there is any, and none that is open at the end
}

// quotes returns the quoted text that has r in it. What opens and what
// closes looks the same, so they are counted from the start of the line. Only
// if that gives nothing are they looked for further away.
func (p *pairFinder) quotes(r edit.Range, quote rune) (edit.Range, bool) {
	t := p.t
	line := t.Line(r.From())
	q := p.quoted[quote]
	if q == nil || q.line != line {
		q = quotedIn(t, line, quote)
		p.quoted[quote] = q
	}
	after := sort.Search(len(q.pairs), func(i int) bool { return q.pairs[i].From() > r.From() })
	// Right between two it is the first.
	for _, x := range q.pairs[max(after-2, 0):after] {
		if x.To() >= r.To() {
			return x, true
		}
	}
	if q.closed {
		return edit.Range{}, false // so r is between two
	}
	from, to := p.quoteBefore(r.From(), quote), -1
	if from >= 0 {
		to = p.quoteFrom(r.To(), quote)
	}
	if to < 0 {
		return edit.Range{}, false
	}
	return edit.Range{Anchor: from, Head: to + utf8.RuneLen(quote)}, true
}

// isAt reports whether a character is where its first byte was found.
func isAt(t text.Rope, at int, c rune) bool {
	if c < utf8.RuneSelf {
		return true
	}
	got, size := t.Rune(at)
	return got == c && size == utf8.RuneLen(c)
}

func firstByte(c rune) byte {
	var b [utf8.UTFMax]byte
	utf8.EncodeRune(b[:], c)
	return b[0]
}

func quotedIn(t text.Rope, line int, quote rune) *quotedLine {
	out := &quotedLine{line: line}
	first, open, escaped := firstByte(quote), -1, false
	forth(t, t.LineStart(line), t.LineEnd(line), func(at int, c byte) bool {
		switch {
		case escaped:
			escaped = false
		case c == '\\':
			escaped = open >= 0
		case c != first || !isAt(t, at, quote):
		case open < 0:
			open = at
		default:
			out.pairs = append(out.pairs, edit.Range{Anchor: open, Head: at + utf8.RuneLen(quote)})
			open = -1
		}
		return true
	})
	out.closed = open < 0 && len(out.pairs) > 0
	return out
}

// quoteBefore returns where the last quote before an offset is, or -1.
func (p *pairFinder) quoteBefore(at int, quote rune) int {
	limit := max(at-maxPair-1, 0)
	if p.many {
		all := p.marksOf(quote)
		if i := sort.SearchInts(all, at) - 1; i >= 0 && all[i] >= limit {
			return all[i]
		}
		return -1
	}
	first := firstByte(quote)
	for at > limit {
		s, start := p.t.Chunk(at - 1)
		i := strings.LastIndexByte(s[:at-start], first)
		if i >= 0 && start+i >= limit && isAt(p.t, start+i, quote) {
			return start + i
		}
		at = start + max(i, 0)
	}
	return -1
}

// quoteFrom returns where the first quote from an offset on is, or -1.
func (p *pairFinder) quoteFrom(at int, quote rune) int {
	limit := min(at+maxPair, p.t.Len())
	if p.many {
		all := p.marksOf(quote)
		if i := sort.SearchInts(all, at); i < len(all) && all[i] < limit {
			return all[i]
		}
		return -1
	}
	return indexFrom(p.t, at, limit, quote)
}

func indexFrom(t text.Rope, at, limit int, c rune) int {
	if at >= limit {
		return -1
	}
	first := firstByte(c)
	for s := range t.Chunks(at, limit) {
		for from := 0; ; {
			i := strings.IndexByte(s[from:], first)
			if i < 0 {
				break
			}
			if from += i; isAt(t, at+from, c) {
				return at + from
			}
			from++
		}
		at += len(s)
	}
	return -1
}

func (p *pairFinder) marksOf(quote rune) []int {
	all, ok := p.marks[quote]
	if !ok {
		for at := indexFrom(p.t, p.from, p.to, quote); at >= 0; at = indexFrom(p.t, at+1, p.to, quote) {
			all = append(all, at)
		}
		p.marks[quote] = all
	}
	return all
}
