package syntax

import (
	"cmp"
	"slices"
	"sort"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
)

// Bracket is a bracket in code, and how many are open around it.
type Bracket struct{ At, Depth int }

// prose are the languages that are mostly in others, and whose brackets are part of a text, or of
// a comment or a string there.
var prose = map[string]bool{"markdown": true, "markdown.inline": true, "markdown_inline": true, "comment": true, "regex": true, "jsdoc": true, "edoc": true, "luadoc": true, "strictdoc": true, "doxyfile": true, "rst": true, "printf": true}

// Brackets returns the round, square and curly brackets in a part of the text, in their order. It
// goes down only into what reaches into that part, as it is asked for whenever the screen is
// drawn.
func (t *Tree) Brackets(from, to int) (out []Bracket) {
	defer func() {
		if recover() != nil {
			out = nil // as for parse
		}
	}()
	return t.brackets(from, to, 0)
}

func (t *Tree) brackets(from, to, depth int) (out []Bracket) {
	if !prose[t.lang.Name] {
		t.walk(t.tree.RootNode(), from, to, depth, func(b Bracket) { out = append(out, b) })
	}
	i := sort.Search(len(t.inner), func(i int) bool { return t.inner[i].to > from })
	for ; i < len(t.inner) && t.inner[i].from < to; i++ {
		l := t.inner[i]
		around := depth
		if !prose[t.lang.Name] {
			around = t.depthAt(t.tree.RootNode(), l.from, depth)
		}
		found := l.tree.brackets(max(from-l.from, 0), min(to, l.to)-l.from, around)
		if len(found) == 0 {
			continue
		}
		// The tree inside knows more of the same text, as in the macros of Rust.
		seen := map[int]bool{}
		for j := range found {
			found[j].At += l.from
			seen[found[j].At] = true
		}
		out = append(slices.DeleteFunc(out, func(b Bracket) bool { return seen[b.At] }), found...)
	}
	slices.SortStableFunc(out, func(a, b Bracket) int { return cmp.Compare(a.At, b.At) })
	return out
}

// maxBefore is how many of the parts of a node that come before what is looked at are gone through
// for a bracket that is still open there. A list has it at its beginning, however long it is.
const maxBefore = 100

// childAt returns the first child that ends after an offset.
func childAt(n *ts.Node, at int) int {
	return sort.Search(n.ChildCount(), func(i int) bool { return int(n.Child(i).EndByte()) > at })
}

// opened returns how many brackets that begin among the first children of a node are still open
// after those.
func (t *Tree) opened(n *ts.Node, children int) (open int) {
	for i := range min(children, maxBefore) {
		switch t.bracket(n.Child(i)) {
		case 1:
			open++
		case -1:
			open = max(open-1, 0)
		}
	}
	return open
}

func (t *Tree) walk(n *ts.Node, from, to, depth int, f func(Bracket)) {
	first := childAt(n, from)
	outside := depth
	depth += t.opened(n, first)
	for i := first; i < n.ChildCount(); i++ {
		c := n.Child(i)
		a, b := int(c.StartByte()), int(c.EndByte())
		if a >= to {
			return
		}
		switch t.bracket(c) {
		case 1:
			if a < b && b-1 >= from && b-1 < to {
				f(Bracket{b - 1, depth}) // some have a sign before them, as '{ in SystemVerilog
			}
			depth++
		case -1:
			depth = max(depth-1, outside)
			if a < b && a >= from { // or it is missing
				f(Bracket{a, depth})
			}
		default:
			if c.ChildCount() > 0 {
				t.walk(c, from, to, depth, f)
			}
		}
	}
}

// depthAt returns how many brackets are open around an offset.
func (t *Tree) depthAt(n *ts.Node, at, depth int) int {
	for {
		i := childAt(n, at)
		depth += t.opened(n, i)
		if i == n.ChildCount() {
			return depth
		}
		n = n.Child(i)
	}
}

// bracket returns 1 for a node that is an opening bracket, -1 for a closing one, and else 0.
func (t *Tree) bracket(n *ts.Node) int {
	if n.IsNamed() || n.ChildCount() > 0 {
		return 0
	}
	const longest = 3 // with the signs that go with it
	switch kind := n.Type(t.gram.lang); {
	case kind == ")" || kind == "]" || kind == "}":
		return -1
	case kind == "" || len(kind) > longest || !strings.ContainsAny(kind[len(kind)-1:], "([{"):
	case strings.ContainsAny(kind[:len(kind)-1], "()[]{}"):
	default:
		return 1
	}
	return 0
}
