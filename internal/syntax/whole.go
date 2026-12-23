package syntax

import (
	"cmp"
	"slices"
	"sort"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
)

// wholeRoots are the languages with patterns for highlights that begin at the root of a tree,
// and what that is called. Such a pattern goes through all that is in the root, however little
// of the text is asked for, so what they find is only looked for once for a tree.
var wholeRoots = map[string]string{"elm": "file", "gren": "file"}

// part is some of the patterns of a query, with the index that each has in all of it.
type part struct {
	query   *ts.Query
	indexes []int
}

// divide parts the patterns of a query in those that do not begin at the root, and those that do.
func divide(src, root string, all *ts.Query, lang *ts.Language) (near, whole part, err error) {
	var texts [2]strings.Builder
	parts := [2]*part{&near, &whole}
	for i := range all.PatternCount() {
		from, _ := all.StartByteForPattern(uint32(i))
		to := uint32(len(src))
		if i+1 < all.PatternCount() {
			to, _ = all.StartByteForPattern(uint32(i + 1))
		}
		which := 0
		rest, ok := strings.CutPrefix(src[from:to], "("+root)
		if ok && rest != "" && strings.ContainsRune(" \t\r\n", rune(rest[0])) {
			which = 1
		}
		texts[which].WriteString(src[from:to])
		texts[which].WriteByte('\n')
		parts[which].indexes = append(parts[which].indexes, i)
	}
	for i, p := range parts {
		if p.query, err = ts.NewQuery(texts[i].String(), lang); err != nil {
			return part{}, part{}, err
		}
	}
	return near, whole, nil
}

// capture is a span that a pattern has found.
type capture struct {
	Span
	pattern int
}

// captures returns what some patterns find in a part of the text.
func (t *Tree) captures(p part, from, to int) []capture {
	var all []capture
	about := documented{t: t}
	cur := t.exec(p.query, spansDepth)
	cur.SetByteRange(uint32(from), uint32(to))
	for {
		m, ok := cur.NextMatch()
		if !ok {
			return all
		}
		if !about.fits(p.query, m) {
			continue
		}
		pattern := m.PatternIndex
		if p.indexes != nil {
			pattern = p.indexes[pattern]
		}
		for _, c := range m.Captures {
			a, b := c.ByteRange()
			s := Span{int(a), int(b), c.Name}
			if s.From < to && s.To > from && !strings.HasPrefix(s.Scope, "_") {
				all = append(all, capture{s, pattern})
			}
		}
	}
}

// wholeSpans is what the patterns that begin at the root have found in all of the text.
type wholeSpans struct {
	all  []capture // by where they start
	ends []int     // the furthest end of each and those before it
}

// wholeCaptures returns that, and looks for it the first time. The worker that parses does so,
// for it not to hold up what is drawn.
func (t *Tree) wholeCaptures() *wholeSpans {
	t.wholeOnce.Do(func() {
		w := &wholeSpans{}
		t.whole = w // also if this panics, as it would again
		if t.gram.whole.query == nil || len(t.src) == 0 {
			return
		}
		w.all = t.captures(t.gram.whole, 0, len(t.src))
		slices.SortStableFunc(w.all, func(a, b capture) int { return cmp.Compare(a.From, b.From) })
		end := 0
		for _, c := range w.all {
			end = max(end, c.To)
			w.ends = append(w.ends, end)
		}
	})
	return t.whole
}

func (w *wholeSpans) in(from, to int) (out []capture) {
	first := sort.Search(len(w.ends), func(i int) bool { return w.ends[i] > from })
	for _, c := range w.all[first:] {
		if c.From >= to {
			break
		}
		if c.To > from {
			out = append(out, c)
		}
	}
	return out
}
