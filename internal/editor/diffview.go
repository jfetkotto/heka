package editor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/text"
)

// comparison is two views side by side of what a text was and what it is, which scroll
// together. Rows are left empty where only the other one has something.
type comparison struct {
	left, right *View
	was, now    *Document
	back        *Document // what the right view goes back to

	hunks   []diff.Hunk
	a, b    []string // the lines that these are of
	version [2]int   // of the documents, for those
	known   bool
	// leader is the view that the other one follows if neither has the keys.
	leader *View
}

// filler is some rows that are left empty above a line.
type filler struct{ line, rows int }

// errFixed is returned for a change to what a commit has.
var errFixed = errors.New("this is what git has, and not a file to change")

// fixedDocument returns a document with a text that git has.
func fixedDocument(title, name, s string) *Document {
	d := newDocument()
	d.title, d.text, d.fixed = title, text.New(s), true
	d.path = name // which says what language it is
	d.detectLanguage()
	d.path = ""
	return d
}

// compare shows two documents side by side in place of the view. Only those that are
// fixed go when that ends.
func (e *Editor) compare(was, now *Document) error {
	if c := e.view.compared; c != nil {
		e.endCompare(c)
	}
	back := e.view.doc
	left := e.view
	if err := e.splitView(true); err != nil {
		return err
	}
	right := e.view
	for _, d := range []*Document{was, now} {
		if !slices.Contains(e.docs, d) {
			e.docs = append(e.docs, d)
		}
	}
	e.showIn(left, was)
	if now != back {
		e.showIn(right, now)
	}
	c := &comparison{left: left, right: right, was: was, now: now, back: back, leader: right}
	left.compared, right.compared = c, c
	was.bare, now.bare = true, true
	e.mode = Normal
	c.align()
	return nil
}

// align finds out anew what differs, if one of the texts has changed, and which rows to
// leave empty for what is the same to be side by side.
func (c *comparison) align() {
	version := [2]int{c.was.version, c.now.version}
	if c.known && c.version == version {
		return
	}
	c.known, c.version = true, version
	c.a, c.b = diff.Lines(c.was.text.String()), diff.Lines(c.now.text.String())
	c.hunks = diff.Hunks(c.a, c.b)
	c.left.fillers, c.right.fillers = nil, nil
	for _, h := range c.hunks {
		more := (h.BEnd - h.B) - (h.AEnd - h.A)
		if more > 0 {
			c.left.fillers = append(c.left.fillers, filler{h.AEnd, more})
		} else if more < 0 {
			c.right.fillers = append(c.right.fillers, filler{h.BEnd, -more})
		}
	}
}

// follow has the view that has no keys show the same rows as the one that has, with its
// cursor beside the other.
func (c *comparison) follow(e *Editor) {
	if e.view == c.left || e.view == c.right {
		c.leader = e.view
	}
	from, to := c.leader, c.left
	if from == c.left {
		to = c.right
	}
	to.showFrom(from.firstRow())
	to.left = from.left
	t := to.doc.text
	line := min(to.lineIn(from.rowIn(from.doc.text.Line(e.cursor(from)))), lastLine(t))
	if t.Line(to.sel.Primary().Cursor(t)) != line {
		e.setSelection(to, edit.Select(0, edit.Point(t.LineStart(line))))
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
		if !slices.Contains(e.views, c.left) || !slices.Contains(e.views, c.right) || c.left.doc != c.was || c.right.doc != c.now {
			e.endCompare(c)
			continue
		}
		c.align()
	}
}

// followCompared has the views that are compared show the same.
func (e *Editor) followCompared() {
	for _, v := range e.views {
		if c := v.compared; c != nil && v == c.left {
			c.follow(e)
		}
	}
}

// endCompare leaves the right view, with what it showed before.
func (e *Editor) endCompare(c *comparison) {
	for _, v := range []*View{c.left, c.right} {
		v.compared, v.fillers, v.lead = nil, nil, 0
	}
	c.was.bare, c.now.bare = false, false
	if slices.Contains(e.views, c.right) {
		if c.right.doc == c.now && c.now != c.back && slices.Contains(e.docs, c.back) {
			e.showIn(c.right, c.back)
		}
		if slices.Contains(e.views, c.left) && c.left.doc == c.was {
			if e.view == c.left {
				e.focus(c.right)
			}
			e.removeView(c.left)
		}
	} else if slices.Contains(e.views, c.left) && c.left.doc == c.was && slices.Contains(e.docs, c.back) {
		e.showIn(c.left, c.back)
	}
	last := e.last
	for _, d := range []*Document{c.was, c.now} {
		if d.fixed && d.path == "" && slices.Contains(e.docs, d) {
			e.close(d)
		}
	}
	if slices.Contains(e.docs, last) {
		e.last = last
	}
}

// firstRow returns which row of all that the view could show is the first in sight.
func (v *View) firstRow() int { return v.rowIn(v.top) - v.lead }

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
	// From and To are the part of the line that is another, as offsets in the text. They
	// are the same if there is no line to compare it to, or nothing in common.
	From, To int
}

// Differs returns how a line differs, if it does and the view is of a comparison.
func (v *View) Differs(line int) (out LineDiff, ok bool) {
	c := v.compared
	if c == nil || !c.known {
		return out, false
	}
	mine, other := c.a, c.b
	if v == c.right {
		mine, other = c.b, c.a
	}
	for _, h := range c.hunks {
		from, end, at, atEnd := h.A, h.AEnd, h.B, h.BEnd
		out.Kind = DiffRemoved
		if v == c.right {
			from, end, at, atEnd, out.Kind = h.B, h.BEnd, h.A, h.AEnd, DiffAdded
		}
		if line < from {
			break
		}
		if line >= end || line >= len(mine) {
			continue
		}
		if o := at + line - from; o < atEnd {
			a, b := changedPart(strings.TrimRight(mine[line], "\r\n"), strings.TrimRight(other[o], "\r\n"))
			start := v.doc.text.LineStart(line)
			out.From, out.To = start+a, start+b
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
	var starts []int
	for _, h := range v.compared.hunks {
		at := h.A
		if v == v.compared.right {
			at = h.B
		}
		starts = append(starts, min(at, lastLine(v.doc.text)))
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
	go func() {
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
		case strings.Contains(f.Head.Text, "\x00"):
			m.err = errBinary
		default:
			m.was = fixedDocument(atCommit(f.Path, id), f.Path, f.Head.Text)
		}
		messages <- m
	}()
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
	if m.same != "" && m.was.text.String() == now.text.String() {
		e.say("%s", m.same)
		return
	}
	if err := e.compare(m.was, now); err != nil {
		e.fail(err)
		return
	}
	if v := e.view; m.now != nil {
		e.setSelection(v, edit.Select(0, edit.Point(0)))
		if len(v.compared.hunks) > 0 {
			line := min(v.compared.hunks[0].B, lastLine(now.text))
			e.setSelection(v, edit.Select(0, edit.Point(now.text.LineStart(line))))
			e.layout()
			e.align(v.height / 3)
		}
	}
	e.settle()
	if m.say != "" {
		e.say("%s", m.say)
	}
}
