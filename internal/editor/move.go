package editor

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/text"
)

var errNotInHex = errors.New("this is for text, and not for a file in hex")

// moveLines moves the selected lines up or down past the one next to them, as many times as the
// count. A closed fold counts as one line. What moves in the text is the line that is passed, so
// that all there is on the selected ones stays with them.
func (e *Editor) moveSelectedLines(down bool) {
	if e.view.doc.hex != nil {
		e.fail(errNotInHex)
		return
	}
	moved := false
	for range e.times() {
		if !e.passLines(down) {
			break
		}
		moved = true
	}
	if !moved && !e.statusErr {
		e.miss("%s", map[bool]string{true: "this is the last line", false: "this is the first line"}[down])
	}
	e.mode = Normal
}

// passLines moves each run of selected lines by one, and reports whether any did.
func (e *Editor) passLines(down bool) bool {
	v := e.view
	d, t := v.doc, v.doc.text
	end := lastLine(t)
	var runs []fold
	for _, r := range v.sel.Ranges() {
		a, b := lines(t, r)
		a, b = v.head(min(a, end)), min(v.foldEnd(min(b, end)), end)
		if n := len(runs); n > 0 && a <= runs[n-1].last+1 {
			runs[n-1].last = max(runs[n-1].last, b)
		} else {
			runs = append(runs, fold{a, b})
		}
	}
	// passed is a line, or a fold, that goes from one side of a run to the other.
	type passed struct {
		run      edit.Range // of the text
		shift    int        // of that
		from, to int        // of what is passed, without its line ending
		at       int        // where it begins afterwards
	}
	var all []passed
	var changes []edit.Change
	grown := 0 // by the changes so far
	for _, r := range runs {
		run := edit.Range{Anchor: t.LineStart(r.first), Head: t.LineStart(r.last + 1)}
		if down {
			if r.last >= end {
				continue
			}
			from, to := t.LineStart(r.last+1), t.LineStart(v.foldEnd(r.last+1)+1)
			body := t.LineEnd(min(v.foldEnd(r.last+1), end))
			sep, cut := t.Text(body, to), edit.Change{From: from, To: to}
			if sep == "" { // it is the last, so what is before it becomes that
				sep = t.Text(t.LineEnd(r.last), from)
				cut.From -= len(sep)
			}
			put := edit.Change{From: run.Anchor, To: run.Anchor, Text: t.Text(from, body) + sep}
			all = append(all, passed{run, grown + len(put.Text), from, body, run.Anchor + grown})
			changes = append(changes, put, cut)
			grown += len(put.Text) - (cut.To - cut.From)
			continue
		}
		if r.first == 0 {
			continue
		}
		first := v.head(r.first - 1)
		from, body := t.LineStart(first), t.LineEnd(r.first-1)
		sep, cut := t.Text(body, run.Anchor), edit.Change{From: from, To: run.Anchor}
		put := edit.Change{From: run.Head, To: run.Head, Text: t.Text(from, body) + sep}
		at := run.Head
		if t.LineEnd(r.last) == run.Head { // the run has no line ending
			put.Text = sep + t.Text(from, body)
			at += len(sep)
		}
		all = append(all, passed{run, grown - (cut.To - cut.From), from, body, at + grown - (cut.To - cut.From)})
		changes = append(changes, cut, put)
		grown += len(put.Text) - (cut.To - cut.From)
	}
	if len(all) == 0 {
		return false
	}
	c, err := edit.NewChangeSet(t.Len(), changes...)
	if err != nil {
		e.fail(err)
		return false
	}
	var folds []span // those that are passed, where they will be
	for _, p := range d.folded.closed {
		for _, x := range all {
			if x.from <= p.from && p.to <= x.to {
				folds = append(folds, span{p.from - x.from + x.at, p.to - x.from + x.at})
			}
		}
	}
	size := t.Len() + grown
	after := v.sel.Transform(func(r edit.Range) edit.Range {
		for _, x := range all {
			if x.run.From() <= r.From() && r.From() <= x.run.To() && r.To() <= x.run.To() {
				return edit.Range{Anchor: min(r.Anchor+x.shift, size), Head: min(r.Head+x.shift, size)}
			}
		}
		return edit.Range{Anchor: c.MapPos(r.Anchor, edit.After), Head: c.MapPos(r.Head, edit.After)}
	})
	version := d.version
	e.apply(c, after)
	if d.version == version {
		return false
	}
	if len(folds) > 0 {
		d.folded.set(append(slices.Clone(d.folded.closed), folds...))
	}
	return true
}

// swapped is an item of a list to swap with another, which comes after it. The tails are what
// follows each in its line, if that is no more than a comment, to go along.
type swapped struct {
	a, b         edit.Range
	tailA, tailB edit.Range
	first        bool // whether the cursor is on a
}

// swapItems swaps the parameter, port or entry at each cursor with one next to it in the same
// list, as many times as the count. What separates the two stays where it is.
func (e *Editor) swapItems(back bool) {
	if e.view.doc.hex != nil {
		e.fail(errNotInHex)
		return
	}
	for n := range e.times() {
		tree := e.structure()
		if tree == nil {
			return // it has been said why
		}
		if err := e.swapOnce(tree, back); err != nil {
			if n == 0 {
				e.fail(err)
			}
			break
		}
	}
	e.mode = Normal
}

func (e *Editor) swapOnce(tree *syntax.Tree, back bool) error {
	v := e.view
	d, t := v.doc, v.doc.text
	var swaps []swapped
	var first error
	of := map[int]int{} // which swap a range is in
	for i, r := range v.sel.Ranges() {
		s, err := swapFor(d, tree, r, back)
		if err != nil {
			first = cmp.Or(first, err)
			continue
		}
		if n := len(swaps); n > 0 && s.a.From() < swaps[n-1].b.To() {
			continue // another cursor does something with these
		}
		of[i] = len(swaps)
		swaps = append(swaps, s)
	}
	if len(swaps) == 0 {
		return first
	}
	var changes []edit.Change
	for _, s := range swaps {
		put := func(r, text edit.Range) {
			changes = append(changes, edit.Change{From: r.From(), To: r.To(), Text: t.Text(text.From(), text.To())})
		}
		put(s.a, s.b)
		if s.tailA != s.tailB {
			put(s.tailA, s.tailB)
		}
		put(s.b, s.a)
		if s.tailA != s.tailB {
			put(s.tailB, s.tailA)
		}
	}
	c, err := edit.NewChangeSet(t.Len(), changes...)
	if err != nil {
		return err
	}
	// before returns how much the text has grown by the changes before a place.
	before := func(at int) (n int) {
		for _, x := range changes {
			if x.To <= at && x.From < at {
				n += len(x.Text) - (x.To - x.From)
			}
		}
		return n
	}
	i := -1
	after := v.sel.Transform(func(r edit.Range) edit.Range {
		i++
		n, ok := of[i]
		if !ok {
			return edit.Range{Anchor: c.MapPos(r.Anchor, edit.After), Head: c.MapPos(r.Head, edit.After)}
		}
		s := swaps[n]
		from, to := s.b, s.a
		if s.first {
			from, to = s.a, s.b
		}
		shift := to.From() + before(to.From()) - from.From()
		in := func(at int) int { return max(min(at, from.To()), from.From()) + shift }
		return edit.Range{Anchor: in(r.Anchor), Head: in(r.Head)}
	})
	version := d.version
	e.apply(c, after)
	if d.version == version {
		return errFixed
	}
	return nil
}

// swapFor finds the item that a range is in, and the one next to it.
func swapFor(d *Document, tree *syntax.Tree, r edit.Range, back bool) (swapped, error) {
	t := d.text
	item, kind := edit.Range{}, ""
	for _, k := range []string{"parameter", "entry"} {
		o, ok := objectAt(tree.Objects(k, r.From(), r.To()), r, 1)
		if ok && (kind == "" || o.To-o.From < item.Len()) {
			item, kind = edit.Range{Anchor: o.From, Head: o.To}, k
		}
	}
	if kind == "" {
		return swapped{}, errors.New("there is no argument, port or entry here")
	}
	other, ok := neighbour(tree, kind, item, t.Len(), back)
	if !ok {
		return swapped{}, errors.New(nothingBeside(back))
	}
	s := swapped{a: item, b: other, first: true}
	if back {
		s = swapped{a: other, b: item}
	}
	if !separates(tree, t, s.a.To(), s.b.From()) {
		if between := t.Text(s.a.To(), s.b.From()); strings.ContainsAny(between, "()[]{}") || len(between) > 2000 {
			return s, errors.New(nothingBeside(back))
		}
		return s, errors.New("there is something between the two that would not go along")
	}
	if d.Language() == "systemverilog" && typeOfPrevious(t.Text(s.a.From(), s.a.To()), t.Text(s.b.From(), s.b.To())) {
		return s, errors.New("one of the two takes its type from what is before it")
	}
	if t.Line(s.a.To()) < t.Line(s.b.From()) {
		a, okA := tailOf(tree, t, s.a.To())
		b, okB := tailOf(tree, t, s.b.To())
		if okA && okB {
			s.tailA, s.tailB = a, b
		}
	}
	return s, nil
}

func nothingBeside(back bool) string {
	if back {
		return "it is the first in its list"
	}
	return "it is the last in its list"
}

// neighbour returns the item of a kind that comes next after another or before it, and of
// those that are inside each other the outer one.
func neighbour(tree *syntax.Tree, kind string, item edit.Range, size int, back bool) (out edit.Range, ok bool) {
	const far = 1 << 14 // nothing further away is in the same list
	from, to := item.To(), min(item.To()+far, size)
	if back {
		from, to = max(item.From()-far, 0), item.From()
	}
	for _, o := range tree.Objects(kind, from, to) {
		r := edit.Range{Anchor: o.From, Head: o.To}
		switch {
		case r.Empty() || !back && r.From() < item.To() || back && r.To() > item.From():
		case !ok,
			!back && (r.From() < out.From() || r.From() == out.From() && r.To() > out.To()),
			back && (r.To() > out.To() || r.To() == out.To() && r.From() < out.From()):
			out, ok = r, true
		}
	}
	return out, ok
}

// separates reports whether there is only space, one separator and comments in a part of the text.
func separates(tree *syntax.Tree, t text.Rope, from, to int) bool {
	s := []byte(t.Text(from, to))
	for _, o := range tree.Objects("comment", from, to) {
		for i := max(o.From-from, 0); i < min(o.To, to)-from; i++ {
			s[i] = ' '
		}
	}
	rest := strings.Join(strings.Fields(string(s)), "")
	return rest == "" || rest == "," || rest == ";"
}

// tailOf returns what follows an item in its line, after the comma if there is one. ok is false
// if that is more than a comment.
func tailOf(tree *syntax.Tree, t text.Rope, at int) (tail edit.Range, ok bool) {
	end := t.LineEnd(t.Line(at))
	s := t.Text(at, end)
	if rest := strings.TrimLeft(s, " \t"); strings.HasPrefix(rest, ",") {
		at += len(s) - len(rest) + 1
	}
	return edit.Range{Anchor: at, Head: end}, separates(tree, t, at, end) && !strings.ContainsAny(strings.TrimSpace(t.Text(at, min(at+1, end))), ",;")
}

// declares are the words that begin a port or a parameter with a type of its own.
var declares = strings.Fields("input output inout ref const var parameter localparam type logic bit reg wire tri wand wor int integer byte shortint longint time real realtime shortreal string signed unsigned")

// typeOfPrevious reports whether one of two declarations is but a name, as the b of
// "input logic a, b", so that it would mean something else in another place.
func typeOfPrevious(a, b string) bool {
	full := func(s string) bool {
		f := strings.Fields(s)
		return len(f) > 1 && slices.Contains(declares, f[0])
	}
	return full(a) != full(b)
}
