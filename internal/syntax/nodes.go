package syntax

import (
	"bytes"
	"cmp"
	"slices"
	"sort"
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
	type found struct {
		around, inside extent
		open           string // the kind of node that the inside is after
	}
	// Several patterns can match the same object. But one node can also have several in it, such
	// as the types of a group in Go. What tells those apart is where their inside ends.
	type key struct {
		around extent
		end    int // or -1
	}
	var all []*found
	known, filled := map[key]*found{}, map[extent]bool{}
	runs := commentRuns{t: t, last: nothing}
	first, last := from, to
	if kind == "comment" { // which can be on the lines around, if there is only space here
		first = max(len(bytes.TrimRightFunc(t.src[:from], unicode.IsSpace))-1, 0)
		last = len(t.src) - len(bytes.TrimLeftFunc(t.src[to:], unicode.IsSpace))
	}
	cur := t.exec(q, objectsDepth)
	cur.SetByteRange(uint32(first), uint32(min(last+1, len(t.src))))
	for {
		m, ok := cur.NextMatch()
		if !ok {
			break
		}
		// With several captures of one name it is all of them together.
		around, inside, open, closes := nothing, nothing, -1, -1
		opener := ""
		var node *ts.Node
		for _, c := range m.Captures {
			a, b := c.ByteRange()
			switch c.Name {
			case kind + ".around":
				around, node = around.with(extent{int(a), int(b)}), c.Node
			case kind + ".inside":
				inside = inside.with(extent{int(a), int(b)})
			case kind + ".open":
				open, opener = int(b), c.Node.Type(t.gram.lang)
			case kind + ".close":
				closes = int(a)
			}
		}
		// A list is found with all that is in it, however little of that is asked for.
		if around == nothing || around.from > last || around.to <= first && around.from < first {
			continue
		}
		if kind == "comment" {
			if inside == nothing || inside == around { // or it is a form with more in it, as in Clojure
				around, inside = runs.around(node), around
			}
			all = append(all, &found{around: around, inside: inside})
			continue
		}
		if open >= 0 && closes < 0 {
			closes = around.to // nothing says where it ends, as in Ink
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
			f = &found{around, inside, opener}
			known[k], all = f, append(all, f)
		case between && f.open == opener:
			// A constructor in SystemVerilog can begin with super.new(); which is no node of its own.
			f.inside.from = min(f.inside.from, open)
		case between && open > f.inside.from:
			f.inside.from, f.open = open, opener // after a label too
		case between:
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
		if a > to || b <= from && a < from {
			continue
		}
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
	"begin": "end", "module": "endmodule", "macromodule": "endmodule", "function": "endfunction", "task": "endtask",
	"case": "endcase", "casex": "endcase", "casez": "endcase", "randcase": "endcase", "fork": "join",
	"class": "endclass", "package": "endpackage", "interface": "endinterface", "generate": "endgenerate",
	"program": "endprogram", "checker": "endchecker", "primitive": "endprimitive", "table": "endtable", "config": "endconfig",
	"clocking": "endclocking", "covergroup": "endgroup", "property": "endproperty", "sequence": "endsequence",
	"randsequence": "endsequence", "specify": "endspecify",
	"if": "fi", "do": "done",
}

// parts are the nodes of SystemVerilog that have one of two such words in them, and the other one is
// in the node around them.
var parts = map[string]bool{
	"module_keyword": true, "module_ansi_header": true, "module_nonansi_header": true,
	"interface_ansi_header": true, "interface_nonansi_header": true,
	"program_ansi_header": true, "program_nonansi_header": true,
	"udp_ansi_declaration": true, "udp_nonansi_declaration": true,
	"function_body_declaration": true, "task_body_declaration": true,
	"case_keyword": true, "join_keyword": true,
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
		if n.ChildCount() > 0 || n.IsNamed() {
			return false
		}
		// Anything else, such as a comma, can have very many beside it.
		kind := t.word(n)
		if partners[kind] == "" && !closes[kind] {
			return false
		}
		for {
			if m := t.partner(n, kind); m != nil {
				to, ok = int(m.StartByte())+base, true
				return false
			}
			if n = n.Parent(); n == nil || !parts[n.Type(t.gram.lang)] {
				return false
			}
		}
	})
	return to, ok
}

// word returns the kind of a node, which is the same for all that a fork can end with.
func (t *Tree) word(n *ts.Node) string {
	kind := n.Type(t.gram.lang)
	if kind == "join_any" || kind == "join_none" {
		return "join"
	}
	return kind
}

// partner returns what goes with a word of a kind among what is beside a node, or nil.
func (t *Tree) partner(n *ts.Node, kind string) *ts.Node {
	all, i := t.siblings(n)
	if want := partners[kind]; want != "" {
		if m := t.wordIn(all[i+1:], false, func(k string) bool { return k == want }); m != nil {
			return m
		}
	}
	if closes[kind] {
		return t.wordIn(all[:i], true, func(k string) bool { return partners[k] == kind })
	}
	return nil
}

// wordIn returns the first of some nodes that is a word of a kind, or has it in it if it is a part.
// With back it is the last.
func (t *Tree) wordIn(all []*ts.Node, back bool, is func(kind string) bool) *ts.Node {
	for i, c := range all {
		if back {
			c = all[len(all)-1-i]
		}
		if is(t.word(c)) && !c.IsMissing() {
			return c
		}
		if parts[c.Type(t.gram.lang)] {
			if m := t.wordIn(c.Children(), back, is); m != nil {
				return m
			}
		}
	}
	return nil
}
