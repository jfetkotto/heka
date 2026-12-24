package editor

import (
	"cmp"
	"hash/fnv"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/state"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/text"
)

// foldLimit is how long to wait for a server to say what can be folded.
const foldLimit = 2 * time.Second

// FoldingOptions is what can be folded, and how.
type FoldingOptions struct {
	// Markers folds what is between two comments that have Marker in them.
	Markers bool
	Marker  [2]string
	// Syntax folds what the grammar of the language says belongs together.
	Syntax bool
	// Remember closes what was closed when the file was last open.
	Remember bool
	// StartClosed is what is closed in a file that is opened.
	StartClosed StartClosed
}

// StartClosed is which folds are closed to begin with.
type StartClosed int

const (
	CloseNone StartClosed = iota
	CloseMarkers
	CloseAll
)

// fold is some lines that belong together. Closed, only the first one shows.
type fold struct{ first, last int }

func (f fold) has(line int) bool { return f.first <= line && line <= f.last }

// folded are the folds of a document that are closed. They are kept as offsets,
// from the start of the first line to the end of the last, to move with the text.
type folded struct {
	closed []span
	// runs are the lines that do not show, as of a version of the text.
	runs    []hiddenRun
	version int
	known   bool
	// opened is set until the syntax of a text that was just opened is known, if its
	// folds are to be closed then.
	opened bool
	// served are those that a server gave for the version after it.
	served        []fold
	servedVersion int
	failed        error // why it gave none
	// found is what foldable had for this last, as to find it out takes long in a large file and
	// one key for folds often follows another.
	found []fold
	of    foldSource
}

// foldSource is what it depends on what can be folded.
type foldSource struct {
	version int
	lang    *syntax.Language
	parsed  bool
	options FoldingOptions
}

// hiddenRun is lines next to each other that do not show.
type hiddenRun struct {
	first, last int
	before      int // how many do not show before these
}

func (f *folded) set(closed []span) { f.closed, f.known = closed, false }

// change keeps closed folds where they are. One that loses its first or last line
// in part is open from then on: what is left can be something else.
func (f *folded) change(old text.Rope, c edit.ChangeSet) {
	f.opened = false
	if len(f.closed) == 0 {
		return
	}
	var out []span
	var changes []edit.Change
	sameLines := f.known
	for x := range c.Changes() {
		changes = append(changes, x)
		sameLines = sameLines && !strings.Contains(x.Text, "\n") && old.Line(x.From) == old.Line(x.To)
	}
	for _, p := range f.closed {
		i := sort.Search(len(changes), func(i int) bool { return changes[i].To > p.from })
		cut := false
		for ; i < len(changes) && changes[i].From < p.to; i++ {
			x := changes[i]
			cut = cut || x.From < p.from || x.To > p.to
		}
		if !cut {
			out = append(out, span{c.MapPos(p.from, edit.After), c.MapPos(p.to, edit.Before)})
		}
	}
	if sameLines && len(out) == len(f.closed) {
		f.closed = out
		f.version++ // as most typing, it changes nothing about which lines show
		return
	}
	f.set(out)
}

// hidden returns the lines that do not show, in their order.
func (d *Document) hidden() []hiddenRun {
	f := &d.folded
	if len(f.closed) == 0 {
		return nil
	}
	if f.known && f.version == d.version {
		return f.runs
	}
	var all []fold
	kept := f.closed[:0:0]
	for _, p := range f.closed {
		if a, b := d.text.Line(p.from), d.text.Line(p.to); a < b {
			all, kept = append(all, fold{a + 1, b}), append(kept, p)
		}
	}
	slices.SortFunc(all, func(a, b fold) int { return cmp.Compare(a.first, b.first) })
	f.closed, f.runs, f.version, f.known = kept, nil, d.version, true
	before := 0
	for _, x := range all {
		if n := len(f.runs); n > 0 && x.first <= f.runs[n-1].last+1 {
			r := &f.runs[n-1]
			before += max(x.last-r.last, 0)
			r.last = max(r.last, x.last)
			continue
		}
		f.runs = append(f.runs, hiddenRun{x.first, x.last, before})
		before += x.last - x.first + 1
	}
	return f.runs
}

// hidden returns the lines that do not show in the view. A preview has no folds, as
// it is there to show something, and nor do views that are compared.
func (v *View) hidden() []hiddenRun {
	if v.Preview || v.compared != nil {
		return nil
	}
	return v.doc.hidden()
}

// head returns the line that shows for one, which is itself if it does.
func (v *View) head(line int) int {
	runs := v.hidden()
	i := sort.Search(len(runs), func(i int) bool { return runs[i].last >= line })
	if i < len(runs) && runs[i].first <= line {
		return runs[i].first - 1
	}
	return line
}

// foldEnd returns the last of the lines that one line shows for.
func (v *View) foldEnd(line int) int {
	line = v.head(line)
	runs := v.hidden()
	i := sort.Search(len(runs), func(i int) bool { return runs[i].first > line })
	if i < len(runs) && runs[i].first == line+1 {
		return runs[i].last
	}
	return line
}

// Hidden returns how many lines do not show after one that does.
func (v *View) Hidden(line int) int { return v.foldEnd(line) - v.head(line) }

// Shown returns the line that shows for one.
func (v *View) Shown(line int) int { return v.head(line) }

// count returns how many lines show before the one that shows for a line.
func (v *View) count(line int) int {
	line = v.head(line)
	runs := v.hidden()
	i := sort.Search(len(runs), func(i int) bool { return runs[i].first > line })
	if i == 0 {
		return line
	}
	r := runs[i-1]
	return line - r.before - (r.last - r.first + 1)
}

// nth returns the line that has n showing before it. It goes on past the end of the
// text as if there were more.
func (v *View) nth(n int) int {
	runs := v.hidden()
	i := sort.Search(len(runs), func(i int) bool { return runs[i].first-runs[i].before > n })
	if i == 0 {
		return n
	}
	r := runs[i-1]
	return n + r.before + r.last - r.first + 1
}

// LineAt returns the line on a row of the view, which is past the end of the text
// if there is none. Of a row that is left empty it is the line after.
func (v *View) LineAt(row int) int {
	if v.wrapped() {
		p, past := v.move(v.first(), row)
		if past > 0 {
			return v.doc.text.Lines()
		}
		return p.line
	}
	return v.lineIn(v.firstRow() + row)
}

// RowOf returns the row that a line starts on, or would if the view were larger.
func (v *View) RowOf(line int) int {
	if v.wrapped() {
		return v.rowOf(rowPlace{v.head(line), 0})
	}
	return v.rowIn(line) - v.firstRow()
}

// step returns the line that is some rows from another, or the first or last there
// is.
func (v *View) step(line, rows int) int {
	last := v.count(v.doc.text.Lines() - 1)
	return v.nth(max(min(v.count(line)+rows, last), 0))
}

// opens has the closed folds opened that f is true for.
func (d *Document) opens(f func(span) bool) (n int) {
	before := len(d.folded.closed)
	left := slices.DeleteFunc(slices.Clone(d.folded.closed), f)
	if len(left) != before {
		d.folded.set(left)
	}
	return before - len(left)
}

// openAtCursors opens the folds that a cursor is hidden in, but not those that are
// selected as a whole.
func (e *Editor) openAtCursors(v *View) {
	d := v.doc
	if len(d.folded.closed) == 0 {
		return
	}
	insert := e.mode == Insert && v == e.view
	for _, r := range v.sel.Ranges() {
		line := d.text.Line(cursorIn(d.text, r, insert))
		if v.head(line) == line {
			continue
		}
		d.opens(func(p span) bool {
			return d.text.Line(p.from) < line && line <= d.text.Line(p.to) && !(r.From() <= p.from && r.To() >= p.to)
		})
	}
}

func cursorIn(t text.Rope, r edit.Range, insert bool) int {
	if insert {
		return r.Head
	}
	return r.Cursor(t)
}

// closes closes folds, and moves the cursors that would be hidden to where they
// show.
func (e *Editor) closes(d *Document, folds []fold) {
	t := d.text
	closed := slices.Clone(d.folded.closed)
	have := map[span]bool{}
	for _, p := range closed {
		have[p] = true
	}
	for _, f := range folds {
		if p := (span{t.LineStart(f.first), t.LineEnd(f.last)}); !have[p] {
			have[p] = true
			closed = append(closed, p)
		}
	}
	d.folded.set(closed)
	for _, v := range e.views {
		if v.doc != d {
			continue
		}
		insert := e.mode == Insert && v == e.view
		sel := v.sel.Transform(func(r edit.Range) edit.Range {
			at := cursorIn(t, r, insert)
			line := t.Line(at)
			to := v.head(line)
			if to == line || r.From() <= t.LineStart(to) && r.To() >= t.LineEnd(v.foldEnd(line)) {
				return r
			}
			return edit.Point(d.atColumn(to, d.Column(at)))
		})
		if !sel.Equal(v.sel) {
			e.setSelection(v, sel)
		}
	}
}

// foldable returns all that could be folded, in the order it starts, with what is in
// something after that.
func (e *Editor) foldable(d *Document) []fold {
	var out []fold
	o := e.options.Folding
	tree := d.foldTree(o)
	of := foldSource{d.version, d.syntax.lang, tree != nil, o}
	if d.folded.of == of {
		return slices.Clone(d.folded.found) // some take out of it what they do not need
	}
	if tree != nil {
		var single func(comment string) bool
		if o.Markers { // what one begins or ends is not the comments next to it
			single = func(s string) bool { return strings.Contains(s, o.Marker[0]) || strings.Contains(s, o.Marker[1]) }
		}
		for _, f := range tree.Folds(single) {
			if f, ok := d.foldLines(f.From, f.To); ok {
				out = append(out, f)
			}
		}
	}
	d.folded.found, d.folded.of = d.withMarked(out, o), of
	return slices.Clone(d.folded.found)
}

// withMarked adds the folds between markers to others. Of those it leaves out the ones that
// have only one end of a pair of markers in them, which the user has put there on purpose.
func (d *Document) withMarked(folds []fold, o FoldingOptions) []fold {
	if !o.Markers {
		return sortFolds(folds)
	}
	marked := d.markerFolds(o.Marker)
	return sortFolds(append(notAcross(folds, marked), marked...))
}

// notAcross returns the folds that neither begin in one of others and end after it, nor the
// other way around.
func notAcross(folds, others []fold) []fold {
	// There can be many of both, so they are not compared one by one.
	byFirst, byLast := slices.Clone(others), slices.Clone(others)
	slices.SortFunc(byFirst, func(a, b fold) int { return cmp.Compare(a.first, b.first) })
	slices.SortFunc(byLast, func(a, b fold) int { return cmp.Compare(a.last, b.last) })
	lasts := largestOf(len(others), func(i int) int { return byFirst[i].last })
	firsts := largestOf(len(others), func(i int) int { return -byLast[i].first })
	// from returns how many of them begin, or end, before a line.
	from := func(list []fold, line func(fold) int, at int) int {
		i, _ := slices.BinarySearchFunc(list, at, func(f fold, at int) int { return cmp.Compare(line(f), at) })
		return i
	}
	first, last := func(f fold) int { return f.first }, func(f fold) int { return f.last }
	return slices.DeleteFunc(folds, func(f fold) bool {
		return lasts.in(from(byFirst, first, f.first+1), from(byFirst, first, f.last+1)) > f.last ||
			-firsts.in(from(byLast, last, f.first), from(byLast, last, f.last)) < f.first
	})
}

// largest is some numbers, and the larger of each two, of those each two and so on, to find the
// largest of any that follow each other without looking at all of them. The numbers are in the
// second half.
type largest []int

func largestOf(n int, at func(int) int) largest {
	l := make(largest, 2*n)
	for i := range n {
		l[n+i] = at(i)
	}
	for i := n - 1; i > 0; i-- {
		l[i] = max(l[2*i], l[2*i+1])
	}
	return l
}

// in returns the largest of the numbers from a up to but not including b. Without any it is less
// than all there are, also with the sign turned round.
func (l largest) in(a, b int) int {
	most := -math.MaxInt
	for a, b = a+len(l)/2, b+len(l)/2; a < b; a, b = a/2, b/2 {
		if a%2 == 1 {
			most = max(most, l[a])
			a++
		}
		if b%2 == 1 {
			b--
			most = max(most, l[b])
		}
	}
	return most
}

func sortFolds(all []fold) []fold {
	slices.SortFunc(all, func(a, b fold) int { return cmp.Or(cmp.Compare(a.first, b.first), cmp.Compare(b.last, a.last)) })
	return slices.Compact(all)
}

// folds returns what can be folded in the document in view. If the language has no
// grammar, a server can know.
func (e *Editor) folds() []fold {
	d := e.view.doc
	out := e.foldable(d)
	if e.options.Folding.Syntax && d.structure() == nil {
		out = d.withMarked(append(out, e.servedFolds()...), e.options.Folding)
	}
	return out
}

// noFold says that there is none, unless that is as a server did not answer.
func (e *Editor) noFold(s string) {
	if err := e.view.doc.folded.failed; err != nil {
		e.fail(err)
		return
	}
	e.say("%s", s)
}

func (d *Document) foldTree(o FoldingOptions) *syntax.Tree {
	if !o.Syntax {
		return nil
	}
	return d.structure()
}

// servedFolds returns the folds that a server knows of, for a text whose grammar has
// none. It is a key that asks for them, so it waits for the answer.
func (e *Editor) servedFolds() []fold {
	d := e.view.doc
	f := &d.folded
	if f.served != nil && f.servedVersion == d.version {
		return f.served
	}
	f.failed = nil
	s, err := e.serverFor("foldingRange", "folding")
	if err != nil {
		return nil
	}
	version := d.version
	answer, err := e.waitFor(s, "textDocument/foldingRange", map[string]any{"textDocument": map[string]any{"uri": d.uri}}, foldLimit)
	if err != nil {
		f.failed = err
		return nil
	}
	ranges, err := lsp.ParseFolds(answer)
	if err != nil || d.version != version || s.client == nil {
		return nil
	}
	enc := s.client.Encoding()
	out := []fold{}
	for _, r := range ranges {
		from, to := enc.Offset(d.text, r.Start), enc.Offset(d.text, r.End)
		if from >= to {
			continue
		}
		if f, ok := d.foldLines(from, to); ok {
			out = append(out, f)
		}
	}
	f.served, f.servedVersion = out, version
	return out
}

// foldLines returns the lines that a part of the text folds, if there is more than
// one. The last line is not one of them if it goes on with something else, as in
// } else {, which would not show then.
func (d *Document) foldLines(from, to int) (fold, bool) {
	t := d.text
	f := fold{t.Line(from), t.Line(to)}
	rest := strings.TrimLeft(t.Text(to, t.LineEnd(f.last)), " \t)]},;")
	if rest != "" && !(d.syntax.lang != nil && slices.ContainsFunc(d.syntax.lang.CommentStarts(), func(s string) bool { return strings.HasPrefix(rest, s) })) {
		f.last--
	}
	return f, f.first < f.last
}

// markerFolds returns what is between markers. They are in comments, if the language
// has any, as braces in a row can also be code. A number after one is its level: it
// ends all from that level on.
func (d *Document) markerFolds(marker [2]string) []fold {
	all := d.text.String()
	if marker[0] == "" || marker[1] == "" || !strings.Contains(all, marker[0]) {
		return nil
	}
	var starts []string
	if l := d.syntax.lang; l != nil {
		starts = l.CommentStarts()
	}
	// commentIn returns from where on a line is a comment, or more than it has if it is none.
	commentIn := func(s string) int {
		if len(starts) == 0 {
			return 0
		}
		first := len(s) + 1
		for _, c := range starts {
			if i := strings.Index(s, c); i >= 0 {
				first = min(first, i+len(c))
			}
		}
		return first
	}
	type open struct {
		line, level int
		numbered    bool
	}
	var out []fold
	var stack []open
	end := func(line int) {
		o := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if o.line < line {
			out = append(out, fold{o.line, line})
		}
	}
	line := 0
	for s := range strings.Lines(all) {
		// Where each marker is next, and where the comment begins. A line can have very many of
		// them, and is not to be gone through again for each.
		next, comment := [2]int{-1, -1}, -1
		for at := 0; ; {
			for i, m := range marker {
				if next[i] < at {
					next[i] = len(s)
					if n := strings.Index(s[at:], m); n >= 0 {
						next[i] = at + n
					}
				}
			}
			from, size, starting := next[1], len(marker[1]), next[0] < next[1]
			if starting {
				from, size = next[0], len(marker[0])
			}
			if from == len(s) {
				break
			}
			at = from + size
			if comment < 0 {
				comment = commentIn(s)
			}
			if from < comment {
				continue
			}
			level, numbered := 0, false
			if at < len(s) && s[at] >= '1' && s[at] <= '9' {
				level, numbered = int(s[at]-'0'), true
			}
			switch {
			case starting:
				for numbered && len(stack) > 0 && stack[len(stack)-1].level >= level {
					end(line - 1)
				}
				if !numbered {
					level = 1
					if len(stack) > 0 {
						level = stack[len(stack)-1].level + 1
					}
				}
				stack = append(stack, open{line, level, numbered})
			case numbered:
				for len(stack) > 0 && stack[len(stack)-1].level >= level {
					end(line)
				}
			case len(stack) > 0:
				end(line)
			}
		}
		line++
	}
	for len(stack) > 0 {
		if !stack[len(stack)-1].numbered {
			stack = stack[:len(stack)-1] // a mistake, which must not hide the rest
			continue
		}
		end(lastLine(d.text))
	}
	return out
}

// startFolds closes what is to be closed in a document that was just opened: what was
// closed the last time, or what the options say if there was none.
func (e *Editor) startFolds(d *Document) {
	o := e.options.Folding
	if o.Remember {
		last := d.found.Last
		if lost := d.found.Lost; len(lost) > 0 && (last == nil || lost[0].Time.After(last.Time)) {
			last = lost[0]
		}
		if last != nil && last.Folded {
			line := d.text.Line(d.sel.Primary().Cursor(d.text))
			row := line - d.top
			kept := d.keptFolds(last.Folds)
			if o.Markers {
				kept = notAcross(kept, d.markerFolds(o.Marker))
			}
			e.closes(d, kept)
			d.top = (&View{doc: d}).step(line, -row) // as many rows above it as there were
			return
		}
	}
	if o.StartClosed == CloseNone {
		return
	}
	if o.Markers {
		e.closes(d, d.markerFolds(o.Marker))
	}
	d.folded.opened = o.StartClosed == CloseAll && o.Syntax
}

// startSyntaxFolds closes those of the grammar, when the text was parsed.
func (e *Editor) startSyntaxFolds(d *Document) {
	if d.folded.opened {
		d.folded.opened = false
		e.closes(d, e.foldable(d))
	}
}

// closedAt returns the largest closed fold that a line shows for, or nil.
func (v *View) closedAt(line int) *fold {
	var out *fold
	t := v.doc.text
	for _, p := range v.doc.folded.closed {
		if f := (fold{t.Line(p.from), t.Line(p.to)}); f.first < f.last && v.head(f.first) == v.head(line) && f.has(line) && (out == nil || f.last-f.first > out.last-out.first) {
			out = &f
		}
	}
	return out
}

// foldsAt returns the folds that a line is in, the smallest first.
func (e *Editor) foldsAt(line int) []fold {
	out := slices.DeleteFunc(e.folds(), func(f fold) bool { return !f.has(line) })
	slices.SortStableFunc(out, func(a, b fold) int { return cmp.Compare(a.last-a.first, b.last-b.first) })
	return out
}

// foldLine returns the line that a command for a fold is about.
func (e *Editor) foldLine() int { return e.view.head(e.view.doc.text.Line(e.cursor(e.view))) }

// closeFold closes the smallest fold around the cursor that is open, or that with
// all there is in it.
func (e *Editor) closeFold(deep bool) {
	v, d, line := e.view, e.view.doc, e.foldLine()
	var f *fold
	for _, x := range e.foldsAt(line) {
		if x.first < line || x.last > v.foldEnd(line) { // or it would hide nothing more
			f = &x
			break
		}
	}
	if f == nil {
		e.noFold("there is nothing to fold here")
		return
	}
	folds := []fold{*f}
	if deep {
		folds = slices.DeleteFunc(e.folds(), func(x fold) bool { return x.first < f.first || x.last > f.last })
	}
	e.closes(d, folds)
}

// foldsKept returns the closed folds as they are kept between sessions.
func (d *Document) foldsKept() (out []state.Fold) {
	t := d.text
	for _, p := range d.folded.closed {
		if a, b := t.Line(p.from), t.Line(p.to); a < b {
			out = append(out, state.Fold{Line: a, Count: b - a + 1, First: d.sum(a, a), Last: d.sum(b, b), All: d.sum(a, b)})
		}
	}
	slices.SortFunc(out, func(a, b state.Fold) int { return cmp.Compare(a.Line, b.Line) })
	return out
}

// sum tells some lines from others.
func (d *Document) sum(first, last int) uint64 {
	h := fnv.New64a()
	h.Write([]byte(d.text.Text(d.text.LineStart(first), d.text.LineEnd(last))))
	return h.Sum64()
}

// keptFolds finds those that were closed in the text as it is now. One whose first
// and last line are not where they should be is looked for elsewhere, but then all of it
// has to be the same, as many folds can start and end alike.
func (d *Document) keptFolds(kept []state.Fold) (out []fold) {
	if len(kept) == 0 {
		return nil
	}
	lines := make([]uint64, d.text.Lines())
	at := map[uint64][]int{}
	for i := range lines {
		lines[i] = d.sum(i, i)
		at[lines[i]] = append(at[lines[i]], i)
	}
	away := func(a, b int) int { return max(a-b, b-a) }
	moved := 0 // what is before one mostly moved all that follow
	for _, k := range kept {
		best, want := -1, k.Line+moved
		fits := func(line int) bool {
			end := line + k.Count - 1
			return k.Count > 1 && line >= 0 && end < len(lines) && lines[line] == k.First && lines[end] == k.Last
		}
		if fits(want) {
			out = append(out, fold{want, want + k.Count - 1})
			continue
		}
		for _, line := range at[k.First] {
			if fits(line) && d.sum(line, line+k.Count-1) == k.All && (best < 0 || away(line, want) < away(best, want)) {
				best = line
			}
		}
		if best >= 0 {
			out, moved = append(out, fold{best, best + k.Count - 1}), best-k.Line
		}
	}
	return out
}

// openFold opens the fold that is closed at the cursor, or that with all there is in
// it.
func (e *Editor) openFold(deep bool) {
	v, d, line := e.view, e.view.doc, e.foldLine()
	f := v.closedAt(line)
	if f == nil && deep {
		if around := e.foldsAt(line); len(around) > 0 {
			f = &around[0]
		}
	}
	if f == nil {
		e.say("there is no closed fold here")
		return
	}
	n := d.opens(func(p span) bool {
		a, b := d.text.Line(p.from), d.text.Line(p.to)
		return a == f.first && b == f.last || deep && a >= f.first && b <= f.last
	})
	if n == 0 {
		e.say("there is no closed fold here")
	}
}

func (e *Editor) toggleFold() {
	if e.view.closedAt(e.foldLine()) != nil {
		e.openFold(false)
	} else {
		e.closeFold(false)
	}
}

func (e *Editor) openAllFolds() { e.view.doc.folded.set(nil) }

func (e *Editor) closeAllFolds() {
	all := e.folds()
	if len(all) == 0 {
		e.noFold("there is nothing to fold here")
		return
	}
	e.closes(e.view.doc, all)
}

// gotoFold goes to the start of the next fold, or of the one before. Those in one
// that is closed are passed over.
func (e *Editor) gotoFold(back bool) {
	v, line := e.view, e.foldLine()
	var starts []int
	for _, f := range e.folds() {
		if v.head(f.first) == f.first && (back && f.first < line || !back && f.first > line) {
			starts = append(starts, f.first)
		}
	}
	starts = slices.Compact(starts)
	if len(starts) == 0 {
		e.noFold("there is no other fold")
		return
	}
	i := min(e.times(), len(starts)) - 1
	if back {
		i = len(starts) - 1 - i
	}
	t := v.doc.text
	at := t.LineStart(starts[i])
	at += len(leadingSpace(t, at, t.LineEnd(starts[i])))
	e.jump(func() { e.setSelection(v, edit.Select(0, e.moveTo(t, v.sel.Primary(), at))) })
}

// markFold puts markers around the selected lines, and leaves the cursor where the
// name of the fold goes.
func (e *Editor) markFold() {
	o := e.options.Folding
	if !o.Markers {
		e.say("folds with markers are turned off")
		return
	}
	v := e.view
	d, t := v.doc, v.doc.text
	if d.fixed {
		e.fail(v.whyFixed())
		return
	}
	first, last := lines(t, v.sel.Primary())
	first, last = v.head(first), min(v.foldEnd(last), lastLine(t))
	before, after := "", ""
	if l := d.syntax.lang; l != nil {
		before, after = l.Comment()
	}
	if before != "" {
		before += " "
	}
	if after != "" {
		after = " " + after
	}
	ws := leadingSpace(t, t.LineStart(first), t.LineEnd(first))
	start := ws + before + o.Marker[0] + " "
	from, to := t.LineStart(first), t.LineEnd(last)
	e.changeLines([]edit.Change{
		{From: from, To: from, Text: start + after + d.eol},
		{From: to, To: to, Text: d.eol + ws + before + o.Marker[1] + after},
	})
	e.setSelection(v, edit.Select(0, edit.Point(from+len(start))))
	e.mode = Insert
}
