package syntax

import (
	"bytes"
	"cmp"
	"iter"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	ts "github.com/odvcencio/gotreesitter"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// Tree is the structure of a text. It is not changed after it is made, so any
// goroutine can read it.
type Tree struct {
	lang *Language
	gram *grammar
	src  []byte
	tree *ts.Tree
	long bool // whether it was made with gram.long
	// inner are the parts that are in a language of their own, in order.
	inner []layer
	// ends are the largest ends of those up to each of inner. One can have the next ones in it, such
	// as the arguments of a macro in Rust with a comment among them.
	ends []int

	wholeOnce sync.Once
	whole     *wholeSpans

	last list // that siblings has made
}

type layer struct {
	from, to int
	tree     *Tree // with offsets that start at from
}

// MaxSize is the longest text that is parsed. The time that takes shows
// nowhere, as it is not done where keys are handled, but the memory would: a tree
// takes up to 70 times as much as its text.
const MaxSize = 8 << 20

// parseLimit is how long parsing can take. Files that make sense take much less, but some
// scanners look through all that follows, again and again if none of it is ever closed.
var parseLimit = 30 * time.Second

// Parse returns the structure of t, or nil if there is none to be had. old can
// be the tree of an earlier text, and since the change from that one to t:
// most languages are then much quicker to parse.
func (l *Language) Parse(t text.Rope, old *Tree, since edit.ChangeSet) *Tree {
	if t.Len() > MaxSize {
		return nil
	}
	var prior *ts.Tree
	if old != nil && old.lang == l && l.reuses {
		prior = old.edited(t, since)
	}
	tree := l.parse([]byte(t.String()), prior, old, 0)
	if tree != nil {
		// The first use of a query takes a while for the larger grammars. That
		// is better done here than where the result is drawn, as is what has to be
		// looked for in all of the text.
		tree.Spans(0, min(len(tree.src), 200))
	}
	return tree
}

// onlyLF are the languages that have mistakes with \r\n at the ends of lines, as their grammars, or the
// scanners of those, know of \n alone. The parser gets a space for the \r then, which moves nothing.
var onlyLF = map[string]bool{"gemini": true, "hoon": true, "hyprlang": true, "mermaid": true, "moonbit": true, "rescript": true, "task": true, "varlink": true, "xit": true}

// parse parses src, which is in as many other languages as depth says. A mistake in a
// parser must not take the editor down with it, so a panic counts as a text that has no
// structure.
func (l *Language) parse(src []byte, prior *ts.Tree, old *Tree, depth int) (out *Tree) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	g := l.get()
	if g == nil {
		return nil
	}
	lang, long := g.lang, g.long != nil && bytes.Count(src, []byte("\n")) > manyLines
	if long {
		if lang = g.long(); lang == nil {
			return nil
		}
	}
	p := ts.NewParser(lang)
	p.SetTimeoutMicros(uint64(parseLimit.Microseconds()))
	in := src
	if onlyLF[l.Name] {
		in = bytes.ReplaceAll(src, []byte("\r\n"), []byte(" \n"))
	}
	var tree *ts.Tree
	var err error
	if prior != nil && !long && !old.long {
		tree, err = p.ParseIncremental(in, prior)
	} else {
		tree, err = p.Parse(in)
	}
	if err != nil || tree == nil || tree.RootNode() == nil || tree.ParseStopReason() == ts.ParseStopTimeout {
		return nil
	}
	if tree.ParseStoppedEarly() && tree.RootNode().ChildCount() == 0 {
		return nil // it took too much memory
	}
	t := &Tree{lang: l, gram: g, src: src, tree: tree, long: long}
	if depth < maxLayers {
		t.parseInner(old, depth+1)
	}
	return t
}

// edited returns a copy of the tree with its offsets moved to where they are
// in now, which is what the parser needs to find what it can keep. It returns
// nil if there were so many changes that nothing would be gained.
func (t *Tree) edited(now text.Rope, since edit.ChangeSet) *ts.Tree {
	const most = 100
	n := 0
	for range since.Changes() {
		if n++; n > most {
			return nil
		}
	}
	point := func(off int) ts.Point {
		line := now.Line(off)
		return ts.Point{Row: uint32(line), Column: uint32(off - now.LineStart(line))}
	}
	out := t.tree.Copy()
	// One at a time, from the front. What is before a change is then as it is
	// now, so only where the deleted text ended has to be worked out.
	for c, at := range since.Changes() {
		start := point(at)
		gone := t.src[c.From:c.To]
		end := start
		for _, b := range gone {
			if end.Column++; b == '\n' {
				end.Row, end.Column = end.Row+1, 0
			}
		}
		out.Edit(ts.InputEdit{
			StartByte: uint32(at), OldEndByte: uint32(at + len(gone)), NewEndByte: uint32(at + len(c.Text)),
			StartPoint: start, OldEndPoint: end, NewEndPoint: point(at + len(c.Text)),
		})
	}
	return out
}

// maxLayers is how many languages can be inside each other. Each has a tree and a text of its
// own, so without a limit a short text that alternates between two of them takes all memory.
const maxLayers = 10

// parseInner parses the parts in other languages, such as the code blocks of
// Markdown. Those that are in old too are taken from there.
func (t *Tree) parseInner(old *Tree, depth int) {
	q := t.gram.injections
	if q == nil {
		return
	}
	type key struct {
		lang *Language
		src  string
	}
	known := map[key]*Tree{}
	if old != nil {
		for _, l := range old.inner {
			known[key{l.tree.lang, string(l.tree.src)}] = l.tree
		}
	}
	about := documented{t: t}
	cur := t.exec(q, spansDepth)
	for {
		m, ok := cur.NextMatch()
		if !ok {
			break
		}
		if !about.fits(q, m) {
			continue
		}
		name := ""
		if set := m.SetValues(q, "injection.language"); len(set) > 0 {
			name = set[0]
		}
		var content *ts.Node
		for _, c := range m.Captures {
			switch c.Name {
			case "injection.language":
				name = c.Text(t.src)
			case "injection.content":
				content = c.Node
			}
		}
		lang := Lookup(strings.TrimSpace(name))
		if lang == nil || content == nil || lang == t.lang {
			continue
		}
		from, to := int(content.StartByte()), int(content.EndByte())
		if from >= to {
			continue
		}
		k := key{lang, string(t.src[from:to])}
		in := known[k]
		if in == nil {
			if in = lang.parse([]byte(k.src), nil, nil, depth); in == nil {
				continue
			}
			known[k] = in
		}
		t.inner = append(t.inner, layer{from, to, in})
	}
	slices.SortStableFunc(t.inner, func(a, b layer) int { return cmp.Compare(a.from, b.from) })
	t.ends = make([]int, len(t.inner))
	end := 0
	for i, l := range t.inner {
		end = max(end, l.to)
		t.ends[i] = end
	}
}

// innerIn returns the parts in other languages that reach into a part of the text, in order.
func (t *Tree) innerIn(from, to int) iter.Seq[layer] {
	return func(yield func(layer) bool) {
		for i := sort.SearchInts(t.ends, from+1); i < len(t.inner) && t.inner[i].from < to; i++ {
			if l := t.inner[i]; l.to > from && !yield(l) {
				return
			}
		}
	}
}

// A query goes no further down than this into nodes that are in each other. For each that a match
// can begin in it keeps something until the end of that, so the time goes with the square of how
// many there are, and these are asked for at each key. Only a text that is made for it has as many
// objects in each other. A long sum or a row of else if is nested too, and is to keep its colours.
const (
	spansDepth   = 4000
	objectsDepth = 1000
)

// exec looks for what a query is for in all of the tree, down to a depth.
func (t *Tree) exec(q *ts.Query, depth uint32) *ts.QueryCursor {
	cur := q.Exec(t.tree.RootNode(), t.gram.lang, t.src)
	cur.SetMaxStartDepth(depth)
	return cur
}

// Span is a part of a text and what it is, as a scope that themes have a style
// for.
type Span struct {
	From, To int
	Scope    string
}

// Spans returns what is in a part of the text, in the order to draw it: where
// two overlap, the later one goes over the other.
func (t *Tree) Spans(from, to int) (out []Span) {
	defer func() {
		if recover() != nil {
			out = nil // as for parse
		}
	}()
	out = t.own(from, to)
	for l := range t.innerIn(from, to) {
		for _, s := range l.tree.Spans(max(from-l.from, 0), min(to, l.to)-l.from) {
			out = append(out, Span{s.From + l.from, s.To + l.from, s.Scope})
		}
	}
	return out
}

func (t *Tree) own(from, to int) []Span {
	if t.gram.highlights == nil || from >= to {
		return nil
	}
	var all []capture
	if t.gram.near.query == nil {
		all = t.captures(part{query: t.gram.highlights}, from, to)
	} else {
		all = append(t.captures(t.gram.near, from, to), t.wholeCaptures().in(from, to)...)
	}
	// What is inside goes over what it is in.
	slices.SortStableFunc(all, func(a, b capture) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(b.To, a.To), cmp.Compare(a.pattern, b.pattern))
	})
	out := make([]Span, 0, len(all))
	for _, c := range all {
		if n := len(out); n > 0 && out[n-1].From == c.From && out[n-1].To == c.To {
			out[n-1] = c.Span // of two on one node, the later pattern counts
		} else {
			out = append(out, c.Span)
		}
	}
	// Only now, or the one inside could not be told from the one outside.
	for i := range out {
		out[i].From, out[i].To = max(out[i].From, from), min(out[i].To, to)
	}
	return out
}
