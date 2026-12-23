package syntax

import (
	"bytes"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"

	ts "github.com/odvcencio/gotreesitter"
)

// Each line of a long comment can be a node of its own. A query can look for all of them together,
// as with (comment)+, but takes the square of how many there are. So the queries only look for one,
// and those beside it are found here.

// list is all that is in a node.
type list struct {
	sync.Mutex
	in  *ts.Node
	all []*ts.Node
}

// siblings returns all that is in the same node as one, and which of them that is. There can be
// very many of them, and to go from each to the next one takes long then, as does it to list them
// for each that is in sight. So the last list is kept.
func (t *Tree) siblings(n *ts.Node) (all []*ts.Node, at int) {
	in := n.Parent()
	if in == nil {
		return []*ts.Node{n}, 0
	}
	t.last.Lock()
	defer t.last.Unlock()
	if in != t.last.in {
		t.last.in, t.last.all = in, in.Children()
	}
	all = t.last.all
	at = sort.Search(len(all), func(i int) bool { return all[i].EndByte() >= n.EndByte() })
	return all, at + max(slices.Index(all[at:], n), 0) // some have nothing in them, and end there too
}

// commentRuns finds where the comments on neighbouring lines are that make up one text.
type commentRuns struct {
	t    *Tree
	in   *ts.Node // what the run is in that was found last
	last extent
}

// around returns the run that a comment is in.
func (r *commentRuns) around(n *ts.Node) extent {
	t, run, in := r.t, extent{int(n.StartByte()), int(n.EndByte())}, n.Parent()
	if in == r.in && r.last.from <= run.from && run.to <= r.last.to {
		return r.last
	}
	all, at := t.siblings(n)
	kind := n.Type(t.gram.lang)
	// more takes in what comes next on one side, and reports whether to go on after that.
	more := func(c *ts.Node) bool {
		a, b := int(c.StartByte()), int(c.EndByte())
		if len(bytes.TrimSpace(t.src[a:b])) == 0 {
			return true // in some languages the line end between two comments is a node
		}
		if c.Type(t.gram.lang) != kind {
			return false
		}
		ends, blank := t.between(min(run.to, b), max(run.from, a))
		if blank && ends <= 1 {
			run = run.with(extent{a, b})
		}
		return blank && ends <= 1
	}
	for i := at - 1; i >= 0 && more(all[i]); i-- {
	}
	for i := at + 1; i < len(all) && more(all[i]); i++ {
	}
	r.in, r.last = in, run
	return run
}

// between returns how many line ends there are between two comments, and whether there is nothing
// but those and spaces. In some languages a comment has those around it in it already.
func (t *Tree) between(from, to int) (ends int, blank bool) {
	from = len(bytes.TrimRightFunc(t.src[:from], unicode.IsSpace))
	to = len(t.src) - len(bytes.TrimLeftFunc(t.src[to:], unicode.IsSpace))
	gap := t.src[from:to]
	return bytes.Count(gap, []byte{'\n'}), len(bytes.TrimSpace(gap)) == 0
}

// documented finds what comes after comments, which is what they can be the documentation of. A
// pattern says what that has to be, with (#set! before "function class").
type documented struct {
	t           *Tree
	in          *ts.Node // what the comments are in that were looked at last
	first, last int      // which of all in that they are, without anything between them
	next        string
}

// fits reports whether a match is what its pattern is for.
func (d *documented) fits(q *ts.Query, m ts.QueryMatch) bool {
	before := m.SetValues(q, "before")
	if len(before) == 0 || len(m.Captures) == 0 {
		return true
	}
	n := m.Captures[0].Node
	in := n.Parent()
	all, at := d.t.siblings(n)
	if in == nil || in != d.in || at < d.first || at > d.last {
		kind := n.Type(d.t.gram.lang)
		d.in, d.first, d.last, d.next = in, at, at, ""
		for d.last+1 < len(all) && all[d.last+1].Type(d.t.gram.lang) == kind {
			d.last++
		}
		if d.last+1 < len(all) {
			d.next = all[d.last+1].Type(d.t.gram.lang)
		}
	}
	return slices.Contains(strings.Fields(before[0]), d.next)
}
