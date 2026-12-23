package editor

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/text"
)

// objectKinds are the text objects that depend on the language, with the key
// that stands for each after mi, ma, ] and [. The name is for the queries and
// for commands, the label for people.
var objectKinds = []struct {
	key         rune
	name, label string
}{
	{'f', "function", "Function"}, {'t', "class", "Class or type"}, {'a', "parameter", "Parameter or argument"}, {'b', "block", "Block"},
	{'i', "instance", "Module instance"}, {'e', "entry", "Entry in list or map"}, {'c', "comment", "Comment"}, {'T', "test", "Test"},
}

// objectOf has the kind of object that a command goes to, by its name.
var objectOf = map[string]string{}

// offers reports whether a command is worth a line among the hints for keys. One that goes
// to a kind of object is not if the languages of the document have none, and nor is one
// for conflicts if there are none, or for a comparison if there is no such thing. Editor.offers
// knows of servers as well.
func (v *View) offers(command string) bool {
	d := v.doc
	switch main := v.merged(); {
	case forConflicts[command]:
		return len(main.doc.Conflicts()) > 0
	case command == "merge_view":
		return len(main.doc.Conflicts()) > 0 || main != v || v.compared != nil && v.compared.merge || d.git.file != nil && d.git.file.Conflict
	case command == "goto_other_column":
		return d.hex != nil
	case command == "diff_put":
		return v.compared != nil
	case command == "diff_get":
		return v.compared != nil && !v.compared.merge
	}
	kind, ok := objectOf[command]
	return !ok || d.hasObjects(kind)
}

func (d *Document) hasObjects(kind string) bool {
	s := &d.syntax
	return s.lang != nil && (s.lang.HasObjects(kind) || s.tree != nil && s.tree.HasObjects(kind))
}

// growth is one step of expanding the selection.
type growth struct {
	before, after edit.Selection
	version       int
}

func (e *Editor) expand() {
	v := e.view
	if v.doc.structure() == nil {
		if _, err := e.serverFor("selectionRange", "selection ranges"); err == nil {
			e.expandByServer()
			return
		}
	}
	tree := e.structure()
	if tree == nil {
		return
	}
	for range e.times() {
		before := v.sel
		e.transform(func(_ text.Rope, r edit.Range) edit.Range {
			if a, b, ok := tree.Expand(r.From(), r.To()); ok {
				return directed(edit.Range{Anchor: a, Head: b}, r)
			}
			return r
		})
		if v.sel.Equal(before) {
			break
		}
		v.grown = append(v.grown, growth{before, v.sel, v.doc.version})
	}
}

// expandByServer has the language server say what is around what is selected, for
// a text that heka has no syntax tree of.
func (e *Editor) expandByServer() {
	v, n := e.view, e.times()
	d, version, before := v.doc, v.doc.version, v.sel
	s, err := e.serverFor("selectionRange", "selection ranges")
	if err != nil {
		e.fail(err)
		return
	}
	var positions []lsp.Position
	for _, r := range before.Ranges() {
		positions = append(positions, s.client.Encoding().Position(d.text, r.From()))
	}
	params := map[string]any{"textDocument": map[string]any{"uri": d.uri}, "positions": positions}
	e.request(s, "textDocument/selectionRange", params, func(s *server, answer json.RawMessage) (func(*Editor), error) {
		around, err := lsp.ParseSelectionRanges(answer)
		if err != nil {
			return nil, err
		}
		return func(e *Editor) {
			if e.view != v || v.doc != d || d.version != version || !v.sel.Equal(before) || len(around) != len(before.Ranges()) {
				return
			}
			enc := s.client.Encoding()
			for range n {
				was := v.sel
				ranges := slices.Clone(was.Ranges())
				for i, r := range ranges {
					for _, o := range around[i] {
						a, b := enc.Offset(d.text, o.Start), enc.Offset(d.text, o.End)
						if a <= r.From() && r.To() <= b && b-a > r.Len() {
							ranges[i] = directed(edit.Range{Anchor: a, Head: b}, r)
							break
						}
					}
				}
				next := edit.Select(was.PrimaryIndex(), ranges...)
				if next.Equal(was) {
					break
				}
				e.setSelection(v, next)
				v.grown = append(v.grown, growth{was, v.sel, version})
				if len(v.sel.Ranges()) != len(around) {
					break // some have become one
				}
			}
		}, nil
	})
}

// shrink goes back to what the selection was expanded from, if that is how it
// came about.
func (e *Editor) shrink() {
	v := e.view
	for range e.times() {
		if n := len(v.grown); n > 0 && v.grown[n-1].version == v.doc.version && v.grown[n-1].after.Equal(v.sel) {
			e.setSelection(v, v.grown[n-1].before)
			v.grown = v.grown[:n-1]
			continue
		}
		v.grown = nil
		tree := e.structure()
		if tree == nil {
			return
		}
		was := v.sel
		e.transform(func(_ text.Rope, r edit.Range) edit.Range {
			if a, b, ok := tree.Shrink(r.From(), r.To()); ok {
				return directed(edit.Range{Anchor: a, Head: b}, r)
			}
			return r
		})
		if v.sel.Equal(was) {
			break
		}
	}
}

func (e *Editor) sibling(back bool) {
	tree := e.structure()
	if tree == nil {
		return
	}
	for range e.times() {
		was := e.view.sel
		e.transform(func(_ text.Rope, r edit.Range) edit.Range {
			if a, b, ok := tree.Sibling(r.From(), r.To(), back); ok {
				return directed(edit.Range{Anchor: a, Head: b}, r)
			}
			return r
		})
		if e.view.sel.Equal(was) {
			break
		}
	}
}

// structure returns the tree of the document, and says so if there is none.
func (e *Editor) structure() *syntax.Tree {
	tree := e.view.doc.structure()
	switch d := e.view.doc; {
	case tree != nil:
	case d.syntax.lang != nil && d.text.Len() > syntax.MaxSize:
		e.say("this file is too large to look at its syntax (more than %d MB)", syntax.MaxSize>>20)
	default:
		e.say("the syntax of this file is not known")
	}
	return tree
}

// gotoObject selects the next object of a kind, or the previous one. The
// cursor goes to its start, as that is what tells one from another.
func (e *Editor) gotoObject(kind string, back bool) {
	tree := e.structure()
	if tree == nil {
		return
	}
	if e.sayNoObjects(kind) {
		return
	}
	n, found := e.times(), false
	e.transform(func(t text.Rope, r edit.Range) edit.Range {
		for range n {
			at := r.From()
			if e.mode == Select {
				at = r.Cursor(t)
			}
			o, ok := nearObject(tree, kind, t.Len(), at, back)
			if !ok {
				break
			}
			found = true
			switch {
			case e.mode != Select:
				r = edit.Range{Anchor: o.To, Head: o.From}
			case back:
				r = e.moveTo(t, r, o.From)
			default:
				r = e.moveTo(t, r, t.PrevGrapheme(o.To))
			}
		}
		return r
	})
	if !found {
		e.say("there is no %s that way", kind)
	}
}

// sayNoObjects reports whether the document cannot have objects of a kind, and says so.
func (e *Editor) sayNoObjects(kind string) bool {
	d := e.view.doc
	if d.hasObjects(kind) {
		return false
	}
	for _, k := range objectKinds {
		if k.name == kind {
			e.say("heka knows no %s in %s", strings.ToLower(k.label), d.Language())
		}
	}
	return true
}

// nearObject returns the first object that starts after an offset, or the last
// one that starts before it. It looks at more and more of the text, as going
// through all of it takes a while for a large file.
func nearObject(tree *syntax.Tree, kind string, size, at int, back bool) (out syntax.Object, ok bool) {
	for n := 1 << 14; ; n *= 4 {
		from, to := at, min(at+n, size)
		if back {
			from, to = max(at-n, 0), at
		}
		for _, o := range tree.Objects(kind, from, to) {
			switch {
			case back && o.From < at && o.From >= from:
				out, ok = o, true
			case !back && o.From > at:
				return o, true
			}
		}
		if ok || back && from == 0 || !back && to == size {
			return out, ok
		}
	}
}

// selectObject selects the object that the next key stands for.
func (e *Editor) selectObject(around bool) {
	n := e.times()
	e.charHints = e.view.doc.objectHints()
	e.onChar = func(c rune) {
		f := e.objectFor(c, around, n)
		if f == nil {
			return
		}
		found, empty := false, false
		e.transform(func(t text.Rope, r edit.Range) edit.Range {
			o, ok := f(t, r)
			switch {
			case !ok:
				return r
			case o.Anchor >= o.Head:
				empty = true // and what comes after it is not what was asked for
				return r
			}
			found = true
			return o
		})
		if !found && empty {
			e.say("there is nothing inside")
		} else if !found {
			e.say("there is no such object here")
		}
	}
}

func (e *Editor) objectFor(c rune, around bool, n int) func(text.Rope, edit.Range) (edit.Range, bool) {
	switch c {
	case 'w', 'W':
		return func(t text.Rope, r edit.Range) (edit.Range, bool) { return wordAt(t, r.Cursor(t), c == 'W', around) }
	case 'p':
		return func(t text.Rope, r edit.Range) (edit.Range, bool) { return paragraphAt(t, r, around, n), true }
	}
	for _, k := range objectKinds {
		if k.key != c {
			continue
		}
		tree := e.structure()
		if tree == nil || e.sayNoObjects(k.name) {
			return nil
		}
		return func(t text.Rope, r edit.Range) (edit.Range, bool) {
			o, ok := objectAt(tree, k.name, r, n)
			if !around {
				return edit.Range{Anchor: o.InsideFrom, Head: o.InsideTo}, ok
			}
			out := edit.Range{Anchor: o.From, Head: o.To}
			if ok && (k.name == "parameter" || k.name == "entry") {
				out = withComma(t, out)
			}
			return out, ok
		}
	}
	if c != 'm' && !isPair(c) {
		e.say("%q is not an object", c)
		return nil
	}
	return func(t text.Rope, r edit.Range) (edit.Range, bool) {
		p, ok := pairAround(t, r, c, n)
		if around {
			return edit.Range{Anchor: p.From(), Head: p.To()}, ok
		}
		return edit.Range{Anchor: t.NextGrapheme(p.From()), Head: t.PrevGrapheme(p.To())}, ok
	}
}

// objectAt returns the nth smallest object that has r in it.
func objectAt(tree *syntax.Tree, kind string, r edit.Range, n int) (syntax.Object, bool) {
	var in []syntax.Object
	for _, o := range tree.Objects(kind, r.From(), r.To()) {
		if o.From <= r.From() && o.To >= r.To() {
			in = append(in, o)
		}
	}
	if len(in) == 0 {
		return syntax.Object{}, false
	}
	slices.SortStableFunc(in, func(a, b syntax.Object) int {
		outside := func(o syntax.Object) int {
			return max(o.InsideFrom-r.From(), 0) + max(r.To()-o.InsideTo, 0)
		}
		return cmp.Or(cmp.Compare(a.To-a.From, b.To-b.From), cmp.Compare(outside(a), outside(b)))
	})
	return in[min(n, len(in))-1], true
}

// withComma extends r over the comma after it, or before it if it is the last
// in a list, so that deleting it leaves a list.
func withComma(t text.Rope, r edit.Range) edit.Range {
	const white = " \t\r\n"
	const far = 1000
	after := t.Text(r.To(), boundary(t, min(r.To()+far, t.Len())))
	if s, ok := strings.CutPrefix(strings.TrimLeft(after, white), ","); ok {
		line := strings.TrimLeft(s, " \t")
		return edit.Range{Anchor: r.From(), Head: r.To() + len(after) - len(line)}
	}
	before := t.Text(boundary(t, max(r.From()-far, 0)), r.From())
	if s, ok := strings.CutSuffix(strings.TrimRight(before, white), ","); ok {
		return edit.Range{Anchor: r.From() - len(before) + len(s), Head: r.To()}
	}
	return r
}

// boundary returns off, or the start of the character that it is inside of.
func boundary(t text.Rope, off int) int {
	for off > 0 && off < t.Len() && !utf8.RuneStart(t.Byte(off)) {
		off--
	}
	return off
}

// wordAt returns the word at an offset, with the spaces next to it if around.
func wordAt(t text.Rope, at int, long, around bool) (edit.Range, bool) {
	line := t.Line(at)
	start := t.LineStart(line)
	s := t.Text(start, t.LineEnd(line))
	class := func(c rune) charClass {
		k := classify(c)
		if long && k == punctuation {
			return wordChar
		}
		return k
	}
	at -= start
	if at >= len(s) {
		return edit.Range{}, false
	}
	c, size := utf8.DecodeRuneInString(s[at:])
	if class(c) == space {
		return edit.Range{}, false
	}
	same := func(d rune) bool { return class(d) == class(c) }
	from := len(strings.TrimRightFunc(s[:at], same))
	to := len(s) - len(strings.TrimLeftFunc(s[at+size:], same))
	if around {
		if rest := strings.TrimLeft(s[to:], " \t"); len(rest) < len(s)-to {
			to = len(s) - len(rest)
		} else if left := len(strings.TrimRight(s[:from], " \t")); left > 0 {
			from = left
		}
	}
	return edit.Range{Anchor: start + from, Head: start + to}, true
}

// paragraphAt returns the paragraph that r is in, and n-1 after it, with the
// empty lines that come next if around.
func paragraphAt(t text.Rope, r edit.Range, around bool, n int) edit.Range {
	first, last := lines(t, r)
	for first > 0 && blank(t, first-1) == blank(t, first) {
		first--
	}
	end := t.Lines() - 1
	for i := range n {
		if i > 0 && last < end {
			last++
		}
		for is := range 2 {
			if is == 1 && !around && i == n-1 {
				break
			}
			if is == 1 && last < end {
				last++
			}
			for last < end && blank(t, last+1) == blank(t, last) {
				last++
			}
		}
	}
	return wholeLines(t, first, last)
}

// brackets are the characters that go in twos, each with its partner.
var brackets = map[rune]rune{'(': ')', '[': ']', '{': '}', '<': '>'}

const quotes = "\"'`"

// pairOf returns what opens and closes a pair, from either of the two. Other
// characters stand for themselves at both ends.
func pairOf(c rune) (opening, closing rune) {
	for a, b := range brackets {
		if c == a || c == b {
			return a, b
		}
	}
	return c, c
}

func isPair(c rune) bool {
	a, b := pairOf(c)
	return a != b || strings.ContainsRune(quotes, c)
}

// pairAround returns the nth smallest pair of a character that has r in it,
// with both of its ends. For 'm' it is any pair, but not that of < and >, as
// they mostly stand for something else.
func pairAround(t text.Rope, r edit.Range, c rune, n int) (edit.Range, bool) {
	if c != 'm' {
		a, b := pairOf(c)
		if a != b {
			return bracketsAround(t, r, a, b, n)
		}
		return quotesAround(t, r, c)
	}
	var all []edit.Range
	for _, c := range "([{" {
		for i := range n {
			if p, ok := bracketsAround(t, r, c, brackets[c], i+1); ok {
				all = append(all, p)
			}
		}
	}
	for _, c := range quotes {
		if p, ok := quotesAround(t, r, c); ok && t.Line(p.From()) == t.Line(p.To()) {
			all = append(all, p)
		}
	}
	if len(all) < n {
		return edit.Range{}, false
	}
	slices.SortFunc(all, func(a, b edit.Range) int { return cmp.Compare(a.Len(), b.Len()) })
	return all[n-1], true
}

// maxPair is how far a bracket is looked for, to either side.
const maxPair = 1 << 20

func bracketsAround(t text.Rope, r edit.Range, opening, closing rune, n int) (edit.Range, bool) {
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

// quotesAround returns the quoted text that has r in it. What opens and what
// closes looks the same, so they are counted from the start of the line. Only
// if that gives nothing are they looked for further away.
func quotesAround(t text.Rope, r edit.Range, quote rune) (edit.Range, bool) {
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

// matchBracket goes to the other end of the pair that the cursor is on, or
// else to the end of the one it is in. With a known syntax, words such as
// begin and end are pairs as well.
func (e *Editor) matchBracket() {
	tree := e.view.doc.structure()
	e.transform(func(t text.Rope, r edit.Range) edit.Range {
		cur := r.Cursor(t)
		if tree != nil {
			if to, ok := tree.Match(cur); ok {
				return e.moveTo(t, r, to)
			}
		}
		p, ok := edit.Range{}, false
		if c, _ := t.Rune(min(cur, t.Len())); isPair(c) {
			p, ok = pairAround(t, edit.Range{Anchor: cur, Head: t.NextGrapheme(cur)}, c, 1)
		}
		if !ok {
			p, ok = pairAround(t, edit.Range{Anchor: cur, Head: t.NextGrapheme(cur)}, 'm', 1)
		}
		if !ok {
			return r
		}
		to := t.PrevGrapheme(p.To())
		if to == cur {
			to = p.From()
		}
		return e.moveTo(t, r, to)
	})
}
