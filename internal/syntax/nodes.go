package syntax

import (
	"bytes"
	"cmp"
	"slices"
	"sort"
	"strings"
	"unicode"

	ts "github.com/odvcencio/gotreesitter"
)

// Object is a part of a text that has a meaning, such as a function, with what
// is inside it. A comment is inside the run of comments that it is in.
type Object struct {
	From, To             int
	InsideFrom, InsideTo int
}

// HasObjects reports whether the language can have objects of a kind, which is what its
// query looks for.
func (l *Language) HasObjects(kind string) bool {
	g := l.get()
	return g != nil && g.hasObjects(kind)
}

// HasObjects reports whether the text can have objects of a kind, in its own language or
// in one that a part of it is in.
func (t *Tree) HasObjects(kind string) bool {
	return t.gram.hasObjects(kind) || slices.ContainsFunc(t.inner, func(l layer) bool { return l.tree.HasObjects(kind) })
}

func (g *grammar) hasObjects(kind string) bool {
	return g.objects != nil && slices.Contains(g.objects.CaptureNames(), kind+".around")
}

// Objects returns the objects of a kind that overlap a part of the text, in
// the order they start. The kinds are function, class, parameter, block,
// instance, entry, comment and test.
func (t *Tree) Objects(kind string, from, to int) (out []Object) {
	defer func() {
		if recover() != nil {
			out = nil // as for parse
		}
	}()
	q := t.gram.objects
	if q == nil {
		return nil
	}
	type found struct{ around, inside extent }
	// Several patterns can match the same object. But one node can also have several in it, such
	// as the types of a group in Go. What tells those apart is where their inside ends.
	type key struct {
		around extent
		end    int // or -1
	}
	var all []*found
	known, filled := map[key]*found{}, map[extent]bool{}
	cur := t.exec(q, objectsDepth)
	cur.SetByteRange(uint32(from), uint32(min(to+1, len(t.src))))
	for {
		m, ok := cur.NextMatch()
		if !ok {
			break
		}
		// With several captures of one name it is all of them together.
		around, inside, open, closes := nothing, nothing, -1, -1
		for _, c := range m.Captures {
			a, b := c.ByteRange()
			switch c.Name {
			case kind + ".around":
				around = around.with(extent{int(a), int(b)})
			case kind + ".inside":
				inside = inside.with(extent{int(a), int(b)})
			case kind + ".open":
				open = int(b)
			case kind + ".close":
				closes = int(a)
			}
		}
		if around == nothing {
			continue
		}
		if kind == "comment" {
			all = append(all, &found{t.commentRun(m, around), around})
			continue
		}
		if inside != nothing && inside.from <= around.from && inside.to < around.to {
			// Many queries take the comma after an item for a part of it. The commands that need
			// that find it themselves.
			if rest := t.src[inside.to:around.to]; string(bytes.TrimSpace(rest)) == "," {
				around = inside
			}
		}
		between := open >= 0 && closes >= open
		if between {
			inside = extent{open, closes}
		}
		k := key{around, -1}
		if inside != nothing && (between || kind == "parameter") {
			k.end = inside.to
		}
		f := known[k]
		switch {
		case f == nil:
			f = &found{around, inside}
			known[k], all = f, append(all, f)
		case between:
			f.inside.from = max(f.inside.from, open) // after a label too
		case inside != nothing:
			f.inside = inside
		}
		filled[around] = filled[around] || inside != nothing
	}
	for _, f := range all {
		if f.inside == nothing && filled[f.around] {
			continue // another match knows more
		}
		// Some nodes have the line end after them.
		a, b := t.trim(f.around.from, f.around.to)
		o := Object{a, b, a, b}
		if f.inside != nothing {
			o.InsideFrom, o.InsideTo = t.trim(f.inside.from, f.inside.to)
		}
		out = append(out, o)
	}
	for _, l := range t.inner {
		if l.from < to && l.to > from {
			for _, o := range l.tree.Objects(kind, max(from-l.from, 0), min(to, l.to)-l.from) {
				out = append(out, Object{o.From + l.from, o.To + l.from, o.InsideFrom + l.from, o.InsideTo + l.from})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Object) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(b.To, a.To))
	})
	return out
}

type extent struct{ from, to int }

var nothing = extent{1, 0}

// with returns the smallest extent that has both in it.
func (x extent) with(y extent) extent {
	if x == nothing {
		return y
	}
	return extent{min(x.from, y.from), max(x.to, y.to)}
}

// commentRun returns where the comments on neighbouring lines are that make
// up one text with the comment of a match.
func (t *Tree) commentRun(m ts.QueryMatch, at extent) extent {
	if len(m.Captures) == 0 {
		return at
	}
	first := m.Captures[0].Node
	joined := func(from, to uint32) bool {
		gap := string(t.src[from:to])
		return strings.TrimSpace(gap) == "" && strings.Count(gap, "\n") <= 1
	}
	kind := first.Type(t.gram.lang)
	for n := first; ; at.from = int(n.StartByte()) {
		p := n.PrevSibling()
		if p == nil || p.Type(t.gram.lang) != kind || !joined(p.EndByte(), n.StartByte()) {
			break
		}
		n = p
	}
	for n := first; ; at.to = int(n.EndByte()) {
		p := n.NextSibling()
		if p == nil || p.Type(t.gram.lang) != kind || !joined(n.EndByte(), p.StartByte()) {
			break
		}
		n = p
	}
	return at
}

// trim returns a part of the text without the spaces at its ends.
func (t *Tree) trim(from, to int) (int, int) {
	s := t.src[from:to]
	left := len(s) - len(bytes.TrimLeftFunc(s, unicode.IsSpace))
	s = bytes.TrimSpace(s)
	if len(s) == 0 {
		return from, from
	}
	return from + left, from + left + len(s)
}

// nodes calls f with the nodes that have all of a part of the text in them,
// from the smallest out, until it returns false. Nodes of the language that
// the part is in come before those of the one around that.
func (t *Tree) nodes(from, to, base int, f func(n *ts.Node, t *Tree, base int) bool) (more bool) {
	for _, l := range t.inner {
		if l.from <= from && to <= l.to {
			if !l.tree.nodes(from-l.from, to-l.from, base+l.from, f) {
				return false
			}
		}
	}
	for n := smallest(t.tree.RootNode(), uint32(from), uint32(to)); n != nil; n = n.Parent() {
		if !f(n, t, base) {
			return false
		}
	}
	return true
}

// smallest returns the smallest node inside another that has a part of the text in it, or that
// one. DescendantForByteRange does the same, but makes a list of all the children of each node on
// the way, and a long file has very many at the top. With many cursors that is done for each.
func smallest(n *ts.Node, from, to uint32) *ts.Node {
	for {
		in := n.Child(sort.Search(n.ChildCount(), func(i int) bool {
			c := n.Child(i)
			a, b := c.StartByte(), c.EndByte()
			return b >= to && (b > from || a == b)
		}))
		if in == nil || in.StartByte() > from {
			return n
		}
		n = in
	}
}

// Expand returns the smallest node that has a part of the text in it and more.
func (t *Tree) Expand(from, to int) (a, b int, ok bool) {
	defer func() { _ = recover() }() // as for parse, with ok false
	t.nodes(from, to, 0, func(n *ts.Node, t *Tree, base int) bool {
		a, b = t.trim(int(n.StartByte()), int(n.EndByte()))
		a, b = a+base, b+base
		ok = a <= from && b >= to && b-a > to-from
		return !ok
	})
	return a, b, ok
}

// Shrink returns the first node inside the smallest one that has a part of the
// text in it.
func (t *Tree) Shrink(from, to int) (a, b int, ok bool) {
	defer func() { _ = recover() }()
	t.nodes(from, to, 0, func(n *ts.Node, t *Tree, base int) bool {
		// Nodes with only one in them look the same, so go on down.
		for n.NamedChildCount() > 0 {
			n = n.NamedChild(0)
			a, b = t.trim(int(n.StartByte()), int(n.EndByte()))
			a, b = a+base, b+base
			if b-a < to-from {
				ok = a >= from && b <= to && a < b
				break
			}
		}
		return false
	})
	return a, b, ok
}

// Sibling returns the node after the smallest one that has a part of the text
// in it, or the one before it. If there is none it looks further out.
func (t *Tree) Sibling(from, to int, back bool) (a, b int, ok bool) {
	defer func() { _ = recover() }()
	t.nodes(from, to, 0, func(n *ts.Node, t *Tree, base int) bool {
		for {
			if back {
				n = n.PrevSibling()
			} else {
				n = n.NextSibling()
			}
			if n == nil {
				return true
			}
			if a, b = t.trim(int(n.StartByte()), int(n.EndByte())); n.IsNamed() && a < b {
				a, b, ok = a+base, b+base, true
				return false
			}
		}
	})
	return a, b, ok
}

// partners has what closes each kind of bracket, where that is one token.
var partners = map[string]string{
	"(": ")", "[": "]", "{": "}", "'{": "}", "[[": "]]", "((": "))", "${": "}", "$(": ")", "(*": "*)",
	"begin": "end", "module": "endmodule", "function": "endfunction", "task": "endtask", "case": "endcase",
	"class": "endclass", "package": "endpackage", "interface": "endinterface", "generate": "endgenerate",
	"if": "fi", "do": "done",
}

// closes has those that close one.
var closes = func() map[string]bool {
	m := map[string]bool{}
	for _, c := range partners {
		m[c] = true
	}
	return m
}()

// Match returns where the bracket is that goes with the one at an offset, also
// if they are words such as begin and end. ok is false if there is none there.
// What is missing in the text can be in the tree all the same.
func (t *Tree) Match(at int) (to int, ok bool) {
	defer func() { _ = recover() }()
	t.nodes(at, at+1, 0, func(n *ts.Node, t *Tree, base int) bool {
		kind := n.Type(t.gram.lang)
		if n.ChildCount() > 0 || n.IsNamed() {
			return false
		}
		// Anything else, such as a comma, can have very many beside it.
		if want := partners[kind]; want != "" {
			for i := n.NextSibling(); i != nil; i = i.NextSibling() {
				if i.Type(t.gram.lang) == want && !i.IsMissing() {
					to, ok = int(i.StartByte())+base, true
					return false
				}
			}
		}
		if closes[kind] {
			for i := n.PrevSibling(); i != nil; i = i.PrevSibling() {
				if partners[i.Type(t.gram.lang)] == kind && !i.IsMissing() {
					to, ok = int(i.StartByte())+base, true
					return false
				}
			}
		}
		return false
	})
	return to, ok
}
