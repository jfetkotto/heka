package editor

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/worker"
)

// comparison is some views side by side, of what a text was and what it is, or of a file
// between the two sides of a merge. They scroll together, and rows are left empty where
// only another one has something.
type comparison struct {
	cols []*column
	main int       // the one that each of the others is compared to, and that stays
	back *Document // what that goes back to
	// merge is set if it is a file with conflicts, between ours and theirs.
	merge bool
	// alone is set if heka was started for it, and leaves with it.
	alone bool

	version []int // of the documents, for what the columns say
	known   bool
	// leader is the view that the others follow if none has the keys.
	leader *View
}

// column is one of the views of a comparison.
type column struct {
	view  *View
	doc   *Document
	lines []string // none in hex: see count and textOf
	// was is how the document was before it was shown in hex for this, or nil.
	was *beforeHex
	// hunks make the main column of this one, and are empty for that itself.
	hunks []diff.Hunk
	// blocks has for each conflict from which line to before which this has its side.
	blocks [][2]int
}

// filler is some rows that are left empty above a line.
type filler struct{ line, rows int }

// errFixed is returned for a change to what a commit has.
var errFixed = errors.New("this is what git has, and not a file to change")

// whyFixed says why the text of the view cannot be changed.
func (v *View) whyFixed() error {
	switch {
	case v.isExplorer():
		return errOnlyTree
	case v.isQuicklist():
		return errOnlyList
	}
	return errFixed
}

// fixedDocument returns a document with a text that git has.
func fixedDocument(title, name, s string) *Document {
	d := newDocument()
	d.title, d.text, d.fixed = title, text.New(s), true
	d.path = name // which says what language it is
	d.detectLanguage()
	d.path = ""
	return d
}

// fixedFile is fixedDocument for the bytes of a file, which may be no text.
func fixedFile(title, name, data string) *Document {
	s, enc := charset.Decode(data)
	d := fixedDocument(title, name, s)
	d.encoding, d.encoded = enc, enc
	return d
}

// compare shows two documents side by side in place of the view. Only those that are
// fixed go when that ends.
func (e *Editor) compare(was, now *Document) error {
	return e.compareAll([]*Document{was, now}, 1, false)
}

// compareAll shows documents side by side in place of the view, of which the main one
// stays when that ends.
func (e *Editor) compareAll(docs []*Document, main int, merge bool) error {
	if c := e.view.compared; c != nil {
		e.endCompare(c)
	}
	if merge && slices.ContainsFunc(docs, func(d *Document) bool { return d.hex != nil }) {
		return errInHex
	}
	c := &comparison{main: main, back: e.view.doc, merge: merge}
	var was []*beforeHex
	if !merge {
		var err error
		if was, err = e.hexTogether(docs, main); err != nil {
			return err
		}
	}
	for i, d := range docs {
		if d.fixed {
			d.tab = docs[main].tab // or the same lines would not look the same
		}
		if i > 0 {
			if err := e.splitView(true); err != nil {
				for _, x := range c.cols[1:] {
					e.removeView(x.view)
				}
				for i, d := range docs {
					e.hexBefore(d, beforeOf(was, i))
				}
				return err
			}
		}
		c.cols = append(c.cols, &column{view: e.view, doc: d, was: beforeOf(was, i)})
	}
	for _, x := range c.cols {
		if !slices.Contains(e.docs, x.doc) {
			e.docs = append(e.docs, x.doc)
		}
		if x.doc != c.back {
			e.showIn(x.view, x.doc)
		}
		x.view.compared, x.doc.bare = c, true
	}
	c.leader = c.cols[main].view
	e.focus(c.leader)
	e.mode = Normal
	c.align()
	return nil
}

// column returns the one that a view is.
func (c *comparison) column(v *View) *column {
	i := slices.IndexFunc(c.cols, func(x *column) bool { return x.view == v })
	if i < 0 {
		return nil
	}
	return c.cols[i]
}

// count returns how many lines the column has.
func (x *column) count() int {
	if h := x.doc.hex; h != nil {
		return h.rows()
	}
	return len(x.lines)
}

// textOf returns some of the lines.
func (x *column) textOf(from, to int) string {
	if x.doc.hex != nil {
		t := x.doc.text
		return t.Text(t.LineStart(from), t.LineStart(to))
	}
	return strings.Join(x.lines[from:to], "")
}

// other returns the column beside one of two.
func (c *comparison) other(x *column) *column {
	if c.cols[0] == x {
		return c.cols[1]
	}
	return c.cols[0]
}

// align finds out anew what differs, if one of the texts has changed, and which rows to
// leave empty for what is the same to be side by side.
func (c *comparison) align() {
	var version []int
	for _, x := range c.cols {
		version = append(version, x.doc.version, x.doc.conflicts.told)
	}
	if c.known && slices.Equal(c.version, version) {
		return
	}
	inHex := c.cols[c.main].doc.hex != nil
	if inHex && c.known && slices.ContainsFunc(c.cols, func(x *column) bool { return !x.doc.hex.since.Empty() }) {
		return // it is half typed, and says nothing yet
	}
	c.known, c.version = true, version
	main := c.cols[c.main]
	if inHex {
		x := c.other(main)
		x.hunks = rowHunks(x.doc.hex, main.doc.hex)
		c.fill()
		return
	}
	for _, x := range c.cols {
		x.lines = diff.Lines(x.doc.text.String())
	}
	if was := c.other(main).doc; was.loose {
		main.lines = diff.Lines(withEndsOf(main.doc.text.String(), was.text.String()))
	}
	for i, x := range c.cols {
		if x == main {
			continue
		}
		if !c.merge {
			x.hunks = diff.Hunks(x.lines, main.lines)
			continue
		}
		list := main.doc.Conflicts()
		x.hunks = sideHunks(x.lines, main.lines, list, i > c.main)
		x.blocks = nil
		for _, b := range list {
			x.blocks = append(x.blocks, [2]int{x.beside(b.Start), x.beside(b.End + 1)})
		}
	}
	c.fill()
}

// sideHunks returns what makes a file with conflicts of one of its sides. Each line of
// the side in a conflict is the one that the file has of it there, and not one that
// happens to be the same in the other side.
func sideHunks(side, file []string, list []diff.Conflict, theirs bool) []diff.Hunk {
	var kept []int // the lines that the file would have with this side taken
	at := 0
	for _, b := range list {
		from, to := b.Start+1, b.Base
		if theirs {
			from, to = b.Mid+1, b.End
		}
		for ; at < b.Start; at++ {
			kept = append(kept, at)
		}
		for at = from; at < to; at++ {
			kept = append(kept, at)
		}
		at = b.End + 1
	}
	for ; at < len(file); at++ {
		kept = append(kept, at)
	}
	taken := make([]string, len(kept))
	for i, line := range kept {
		taken[i] = file[line]
	}

	var out []diff.Hunk
	a, b := 0, 0
	until := func(i, j int) { // the next lines that are the same
		if a < i || b < j {
			out = append(out, diff.Hunk{A: a, AEnd: i, B: b, BEnd: j})
		}
		a, b = i+1, j+1
	}
	i, j := 0, 0
	for _, h := range append(diff.Hunks(side, taken), diff.Hunk{A: len(side), B: len(taken)}) {
		for ; i < h.A; i, j = i+1, j+1 {
			until(i, kept[j])
		}
		i, j = h.AEnd, h.BEnd
	}
	until(len(side), len(file))
	return out
}

// beside returns the line of the column that is beside one of the main column, or that
// would be if there were no empty rows before it.
func (x *column) beside(line int) int {
	by := 0
	for _, h := range x.hunks {
		if line < h.B || line == h.B && h.B < h.BEnd {
			break
		}
		if line < h.BEnd {
			return min(h.A+line-h.B, h.AEnd)
		}
		by = h.AEnd - h.BEnd
	}
	return line + by
}

// fill leaves rows empty, so that each column has as many before a line as the others
// have before what is the same there.
func (c *comparison) fill() {
	// What a column has more than the main one goes before a line of that.
	most, own := map[int]int{}, make([]map[int]int, len(c.cols))
	for i, x := range c.cols {
		own[i] = map[int]int{}
		for _, h := range x.hunks {
			if more := (h.AEnd - h.A) - (h.BEnd - h.B); more > 0 {
				own[i][h.BEnd] = more
				most[h.BEnd] = max(most[h.BEnd], more)
			}
		}
	}
	for i, x := range c.cols {
		rows := map[int]int{}
		for _, h := range x.hunks {
			if less := (h.BEnd - h.B) - (h.AEnd - h.A); less > 0 {
				rows[h.AEnd] += less
			}
		}
		for line, n := range most {
			if n -= own[i][line]; n > 0 {
				rows[x.beside(line)] += n
			}
		}
		x.view.fillers = nil
		for _, line := range slices.Sorted(maps.Keys(rows)) {
			x.view.fillers = append(x.view.fillers, filler{line, rows[line]})
		}
	}
}

// follow has the views that have no keys show the same rows as the one that has, with
// their cursors beside the other.
func (c *comparison) follow(e *Editor) {
	if e.view.compared == c {
		c.leader = e.view
	}
	from := c.leader
	row := from.rowIn(from.doc.text.Line(e.cursor(from)))
	for _, x := range c.cols {
		to := x.view
		if to == from {
			continue
		}
		to.showFrom(from.firstRow())
		to.left = from.left
		t := to.doc.text
		line := min(to.lineIn(row), lastLine(t))
		if t.Line(to.sel.Primary().Cursor(t)) != line {
			e.setSelection(to, edit.Select(0, edit.Point(t.LineStart(line))))
		}
	}
}

// settleCompared ends the comparisons that a view is gone of, or shows something else,
// and brings the others up to date.
func (e *Editor) settleCompared() {
	for _, v := range slices.Clone(e.views) {
		c := v.compared
		if c == nil {
			continue
		}
		if slices.ContainsFunc(c.cols, func(x *column) bool { return !x.shows(e) }) {
			e.endCompare(c)
			continue
		}
		c.align()
	}
}

// shows reports whether the view is still there, with what it is to show.
func (x *column) shows(e *Editor) bool {
	return slices.Contains(e.views, x.view) && x.view.doc == x.doc
}

// followCompared has the views that are compared show the same.
func (e *Editor) followCompared() {
	for _, v := range e.views {
		if c := v.compared; c != nil && v == c.cols[0].view {
			c.follow(e)
		}
	}
}

// endCompare leaves the view of the main column, with what it showed before.
func (e *Editor) endCompare(c *comparison) {
	for _, x := range c.cols {
		x.view.compared, x.view.fillers, x.view.lead = nil, nil, 0
		x.doc.bare = false
	}
	defer func() {
		for _, x := range c.cols {
			e.hexBefore(x.doc, x.was)
		}
	}()
	main := c.cols[c.main]
	stays := main.view
	if !slices.Contains(e.views, stays) {
		stays = nil // another one takes its place
	}
	for _, x := range c.cols {
		switch {
		case !x.shows(e):
		case x == main || stays == nil:
			stays = x.view
			if x.doc != c.back && slices.Contains(e.docs, c.back) {
				e.showIn(x.view, c.back)
			}
		default:
			if e.view == x.view {
				e.focus(stays)
			}
			e.removeView(x.view)
		}
	}
	last := e.last
	for _, x := range c.cols {
		if x.doc.fixed && x.doc.path == "" && slices.Contains(e.docs, x.doc) {
			e.close(x.doc)
		}
	}
	if slices.Contains(e.docs, last) {
		e.last = last
	}
}

// firstRow returns which row of all that the view could show is the first in sight. Of the empty
// rows above its first line there can be fewer by now than when it was scrolled to.
func (v *View) firstRow() int {
	empty := 0
	for _, f := range v.fillers {
		if f.line == v.top {
			empty = f.rows
		}
	}
	return v.rowIn(v.top) - min(v.lead, empty)
}

// showFrom scrolls for a row to be the first. It can be one that is left empty.
func (v *View) showFrom(row int) {
	v.top = max(min(v.lineIn(row), v.doc.text.Lines()-1), 0)
	v.lead = v.rowIn(v.top) - row
}

// scrollBy scrolls by rows, as far as there are any.
func (v *View) scrollBy(rows int) { v.scrollTo(v.firstRow() + rows) }

// scrollTo scrolls for a row to be the first, if there is such a row.
func (v *View) scrollTo(row int) {
	v.showFrom(max(min(row, v.rowIn(v.doc.text.Lines()-1)), 0))
}

// rowIn returns how many rows there are before a line.
func (v *View) rowIn(line int) int {
	row := v.count(line)
	for _, f := range v.fillers {
		if f.line > line {
			break
		}
		row += f.rows
	}
	return row
}

// lineIn returns the line on a row, or the one after it if the row is left empty.
func (v *View) lineIn(row int) int {
	for _, f := range v.fillers {
		if row < f.line {
			break
		}
		if row < f.line+f.rows {
			return f.line
		}
		row -= f.rows
	}
	return v.nth(row)
}

// Filler reports whether a row of the view is left empty, as only what it is compared
// to has something there.
func (v *View) Filler(row int) bool {
	if len(v.fillers) == 0 {
		return false
	}
	row += v.firstRow()
	return v.rowIn(v.lineIn(row)) != row
}

// linesTo returns how many lines it is from one to what is some rows away, which is at
// least one in that direction.
func (v *View) linesTo(line, rows int) int {
	if len(v.fillers) == 0 || rows == 0 {
		return rows
	}
	to := v.lineIn(v.rowIn(line) + rows)
	if rows > 0 {
		return max(to-line, 1)
	}
	if v.rowIn(to) > v.rowIn(line)+rows {
		to-- // it is left empty, and this is the one before
	}
	return min(to-line, -1)
}

// Away returns how many lines further down one is than another, as motions count them.
func (v *View) Away(line, from int) int { return v.count(line) - v.count(from) }

// LineDiff is how a line differs from what it is compared to.
type LineDiff struct {
	Kind DiffKind // DiffAdded or DiffRemoved
	// Parts are what of the line is another, as offsets in the text. There are none if there
	// is no line to compare it to, or nothing in common.
	Parts []edit.Range
}

// Differs returns how a line differs, if it does and the view is of a comparison. The
// file of a merge does from both sides nearly everywhere, so that says nothing of it.
func (v *View) Differs(line int) (out LineDiff, ok bool) {
	c := v.compared
	if c == nil || !c.known {
		return out, false
	}
	mine, other := c.column(v), c.cols[c.main]
	if mine == other && c.merge {
		return out, false
	}
	hunks := mine.hunks
	out.Kind = DiffRemoved
	if mine == other {
		other = c.other(mine)
		hunks, out.Kind = other.hunks, DiffAdded
	}
	for _, h := range hunks {
		from, end, at, atEnd := h.A, h.AEnd, h.B, h.BEnd
		if out.Kind == DiffAdded {
			from, end, at, atEnd = h.B, h.BEnd, h.A, h.AEnd
		}
		if line < from {
			break
		}
		if line >= end || line >= mine.count() {
			continue
		}
		o := at + line - from
		if x := mine.doc.hex; x != nil {
			if o < atEnd {
				out.Parts = x.differing(line, other.doc.hex, o)
			}
			return out, true
		}
		if o < atEnd {
			a, b := changedPart(strings.TrimRight(mine.lines[line], "\r\n"), strings.TrimRight(other.lines[o], "\r\n"))
			start := v.doc.text.LineStart(line)
			if a < b {
				out.Parts = []edit.Range{{Anchor: start + a, Head: start + b}}
			}
		}
		return out, true
	}
	return LineDiff{}, false
}

// changedPart returns which part of a line is not in another. It is empty if they have
// nothing in common but space, as then all of it is.
func changedPart(s, other string) (from, to int) {
	for from < len(s) && from < len(other) && s[from] == other[from] {
		from++
	}
	for from > 0 && from < len(s) && !utf8.RuneStart(s[from]) {
		from--
	}
	to = len(s)
	for n := len(other); to > from && n > from && s[to-1] == other[n-1]; n-- {
		to--
	}
	for to < len(s) && !utf8.RuneStart(s[to]) {
		to++
	}
	if strings.TrimSpace(s[:from]+s[to:]) == "" {
		return 0, 0
	}
	return from, to
}

// gotoDifference goes to the next difference, or the one before.
func (e *Editor) gotoDifference(back bool) {
	v := e.view
	c := v.compared
	c.align()
	mine := c.column(v)
	var starts []int
	for _, x := range c.cols {
		if x != mine && mine != c.cols[c.main] {
			continue // only what differs from the main one is a change
		}
		for _, h := range x.hunks {
			if c.merge && inBlocks(c.cols[c.main].doc.Conflicts(), h) {
				continue // which has marks on its own
			}
			at := h.A
			if x != mine {
				at = h.B
			}
			starts = append(starts, min(at, lastLine(v.doc.text)))
		}
	}
	if c.merge {
		for i, b := range c.cols[c.main].doc.Conflicts() {
			if at := b.Start; mine == c.cols[c.main] {
				starts = append(starts, at)
			} else {
				starts = append(starts, min(mine.blocks[i][0], lastLine(v.doc.text)))
			}
		}
	}
	e.gotoStart(starts, back, "change")
}

// compareCommitted shows what has changed since the last commit, or ends that.
func (e *Editor) compareCommitted() error {
	if c := e.view.compared; c != nil {
		e.endCompare(c)
		return nil
	}
	path, err := e.gitPath()
	if err != nil {
		return err
	}
	v, d, messages := e.view, e.view.doc, e.messages
	worker.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		m := toCompare{view: v, doc: d, same: "nothing has changed since the last commit"}
		f, err := git.Read(ctx, path, nil)
		id := ""
		if err == nil {
			id, err = f.Repo.Head(ctx)
		}
		switch {
		case err != nil:
			m.err = err
		case !f.Head.Exists():
			m.err = errors.New("the last commit does not have this file")
		default:
			data, err := f.HeadData(ctx)
			m.was, m.err = fixedFile(atCommit(f.Path, id), f.Path, data), err
			m.was.loose = f.Loose
		}
		messages <- m
	})
	return nil
}

func atCommit(name, id string) string { return fmt.Sprintf("%s @ %s", name, short(id)) }

// toCompare is what was asked of git to compare.
type toCompare struct {
	view     *View
	doc      *Document // that was in the view
	was, now *Document // now is nil if it is doc
	say      string
	same     string // what to say if they are the same, or "" to show them all the same
	first    bool   // whether to go to what differs first
	alone    bool
	err      error
}

func (m toCompare) apply(e *Editor) {
	switch {
	case m.err != nil:
		e.fail(m.err)
		return
	case e.view != m.view || e.view.doc != m.doc || e.mode == Insert || e.picker != nil || e.prompt != nil:
		return // the user has gone on
	}
	now := m.now
	if now == nil {
		now = m.doc
	}
	if m.same != "" && sameFile(m.was, now) {
		e.say("%s", m.same)
		return
	}
	if err := e.compare(m.was, now); err != nil {
		e.fail(err)
		return
	}
	e.view.compared.alone = m.alone
	if m.now != nil || m.first {
		e.setSelection(e.view, edit.Select(0, edit.Point(0)))
		e.gotoFirst()
	}
	e.settle()
	if m.say != "" {
		e.say("%s", m.say)
	} else {
		e.saySizes()
	}
}
