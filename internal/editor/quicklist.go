package editor

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/text"
)

// quicklist is what a picker found, kept to go through one by one. It shows in a view of
// its own below the others. Its places move with the text, as those of marks do.
type quicklist struct {
	entries []*quickEntry
	at      int       // the one that was gone to last, or -1
	doc     *Document // which is in no list of documents, as it is none to work on
	edits   int       // e.edits when the rows were last looked at
}

type quickEntry struct {
	*place
	note string // what was found there, or "" for the text of the line
	row  [2]string
}

const (
	maxQuickRows  = 10 // of the view, with its status line
	maxQuickWidth = 40 // for the names of files to be of one width
)

var (
	errNoQuicklist = errors.New("there is no quicklist: ctrl-q in a list such as that of space / makes one")
	errOnlyList    = errors.New("d takes out what is selected: the list itself is no text")
)

// isQuicklist reports whether a view shows the quicklist.
func (v *View) isQuicklist() bool { return v.doc.quick != nil }

// keepPicked makes a quicklist of all that fits in the picker, in the order it was found.
func (e *Editor) keepPicked() {
	p := e.picker
	switch {
	case p.at == nil:
		e.fail(errors.New("only a list of places can be a quicklist"))
		return
	case p.loading || p.search != nil && p.search.stale:
		e.fail(errors.New("it is still looking: try again when all is there"))
		return
	case len(p.matches) == 0:
		e.fail(errors.New("there is nothing to keep"))
		return
	}
	items := slices.Clone(p.matches)
	if p.search == nil {
		slices.Sort(items) // and not by how well they fit
	}
	var list []*quickEntry
	for _, i := range items {
		pl, note := p.at(i)
		if pl == nil {
			continue
		}
		c := *pl
		list = append(list, &quickEntry{place: &c, note: note})
	}
	title, _, _ := strings.Cut(p.Title, " (")
	if p.prompt.line != "" {
		title = p.prompt.line
	}
	if p.search != nil && !p.search.ranked { // for n to go on in the files
		e.fail(e.registers.write(searchRegister, []string{p.prompt.line}))
	}
	e.closePicker()
	e.setQuicklist(title, list)
	e.say("%d places: ] q and [ q go through them, and space q shows or hides them", len(list))
}

// setQuicklist replaces the quicklist, and shows it.
func (e *Editor) setQuicklist(title string, list []*quickEntry) {
	opened := e.opened()
	for _, x := range list {
		if x.doc != nil {
			continue
		}
		x.path = opened(x.path)
		if d, _ := e.docOrPath(x.path); d != nil && d.hex == nil {
			x.place.at, x.doc = x.in(d), d
		}
	}
	if e.quick == nil {
		d := newDocument()
		d.fixed = true
		e.quick = &quicklist{doc: d}
		d.quick = e.quick
	}
	q := e.quick
	q.entries, q.at = list, -1
	q.doc.title = "[Quicklist: " + title + "]"
	e.drawQuicklist(true)
	q.doc.sel, q.doc.top = edit.Select(0, edit.Point(0)), 0
	if v := e.quickView(); v != nil {
		v.top = 0
		e.setSelection(v, q.doc.sel)
		return
	}
	e.fail(e.showQuicklist())
}

// quickView returns the view of the quicklist, or nil if it is hidden.
func (e *Editor) quickView() *View {
	if i := slices.IndexFunc(e.views, (*View).isQuicklist); i >= 0 {
		return e.views[i]
	}
	return nil
}

// showQuicklist shows the quicklist below all else. The keys stay where they are.
func (e *Editor) showQuicklist() error {
	if e.h > 0 && e.h < 2*minSplitHeight {
		return errors.New("there is no room to show the quicklist, but ] q goes through it")
	}
	d := e.quick.doc
	v := &View{doc: d, top: d.top, sel: d.sel}
	root := e.splits
	if root.view != nil || root.beside {
		root = &split{nodes: []*split{root}}
	}
	root.nodes = append(root.nodes, &split{view: v})
	e.splits = root
	e.listViews()
	e.markQuick()
	return nil
}

// toggleQuicklist shows the quicklist, or hides it.
func (e *Editor) toggleQuicklist() {
	switch v := e.quickView(); {
	case e.quick == nil:
		e.fail(errNoQuicklist)
	case v != nil:
		e.hideQuicklist(v)
	default:
		if err := e.showQuicklist(); err != nil {
			e.fail(err)
			return
		}
		e.focusQuicklist()
	}
}

func (e *Editor) hideQuicklist(v *View) {
	e.leavePanels()
	e.removeView(v)
}

func (e *Editor) focusQuicklist() {
	if v := e.quickView(); v != nil {
		e.focus(v)
	}
}

// drawQuicklist has the rows say where the places are now, and what is there.
func (e *Editor) drawQuicklist(all bool) {
	q := e.quick
	if q == nil || !all && (q.edits == e.edits || e.mode == Insert) {
		return
	}
	q.edits = e.edits
	changed, width := all, 0
	for _, x := range q.entries {
		if !all && x.doc == nil {
			width = max(width, text.Width(x.row[0]))
			continue // it is as it was
		}
		line, name := x.text, ""
		if x.doc != nil {
			line, name = lineText(x.doc, x.placeRow()), x.doc.Name()
		} else {
			name = (&Document{path: x.path}).Name()
		}
		if x.note != "" {
			line = x.note
		}
		line = strings.NewReplacer("\t", " ", "\r", "", "\n", " ").Replace(strings.TrimSpace(line))
		row := [2]string{fmt.Sprintf("%s:%d", oneLine(name), x.placeRow()+1), line}
		changed = changed || row != x.row
		x.row = row
		width = max(width, text.Width(row[0]))
	}
	if !changed {
		return
	}
	width = min(width, maxQuickWidth)
	var sb strings.Builder
	for i, x := range q.entries {
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(x.row[0])
		sb.WriteString(strings.Repeat(" ", max(width-text.Width(x.row[0]), 0)+2))
		sb.WriteString(x.row[1])
	}
	d, was := q.doc, q.doc.text
	d.version++
	d.text = text.New(sb.String())
	d.sel = edit.Select(0, edit.Point(0))
	if v := e.quickView(); v != nil {
		sel := onLines(v.sel, was, d.text)
		if was.Lines() != d.text.Lines() { // there are other entries on the lines
			sel = edit.Select(0, edit.Point(d.text.LineStart(d.text.Line(sel.Primary().Cursor(d.text)))))
		}
		e.setSelection(v, sel)
		if v != e.view {
			e.markQuick() // and it stays in sight
		}
	}
}

// onLines returns a selection for lines that were written anew: each end of it stays on its line,
// as far in it as it was.
func onLines(s edit.Selection, was, now text.Rope) edit.Selection {
	at := func(old int) int {
		line := was.Line(old)
		start, end := now.LineStart(min(line, lastLine(now))), now.LineEnd(min(line, lastLine(now)))
		if old == was.LineEnd(line) && old > was.LineStart(line) {
			return end
		}
		return now.PrevGrapheme(min(now.NextGrapheme(start+old-was.LineStart(line)), end))
	}
	var out []edit.Range
	for _, r := range s.Ranges() {
		out = append(out, edit.Range{Anchor: at(r.Anchor), Head: at(r.Head)})
	}
	return edit.Select(s.PrimaryIndex(), out...)
}

// placeRow returns the line that an entry is on.
func (x *quickEntry) placeRow() int { return x.place.row() }

// markQuick selects the row of the entry that was gone to last, for it to be seen.
func (e *Editor) markQuick() {
	q, v := e.quick, e.quickView()
	if v == nil || q.at < 0 || q.at >= len(q.entries) {
		return
	}
	t := q.doc.text
	e.setSelection(v, edit.Select(0, edit.Range{Anchor: t.LineEnd(q.at), Head: t.LineStart(q.at)}))
	v.follow(t.LineStart(q.at))
}

// gotoQuick goes to an entry of the quicklist, in a view of files.
func (e *Editor) gotoQuick(i int) {
	q := e.quick
	e.leavePanels()
	q.at = i
	e.markQuick()
	if err := e.goTo(q.entries[i].place); err != nil {
		e.fail(err) // the next can be gone to all the same
		return
	}
	e.say("%d of %d", i+1, len(q.entries))
}

// stepQuick goes to the next entry of the quicklist, or one before.
func (e *Editor) stepQuick(by int) {
	q := e.quick
	switch {
	case q == nil || len(q.entries) == 0:
		e.fail(errNoQuicklist)
	case by > 0 && q.at >= len(q.entries)-1:
		e.miss("this is the last of the quicklist")
	case by < 0 && q.at <= 0:
		e.miss("this is the first of the quicklist")
	default:
		e.gotoQuick(max(min(q.at+by, len(q.entries)-1), 0))
	}
}

// endQuick goes to the first entry of the quicklist, or the last.
func (e *Editor) endQuick(last bool) {
	if q := e.quick; q == nil || len(q.entries) == 0 {
		e.fail(errNoQuicklist)
	} else if last {
		e.gotoQuick(len(q.entries) - 1)
	} else {
		e.gotoQuick(0)
	}
}

// openQuick goes to the entry at the cursor in the quicklist.
func (e *Editor) openQuick() {
	if i := e.view.doc.text.Line(e.cursor(e.view)); i < len(e.quick.entries) {
		e.gotoQuick(i)
	}
}

// dropQuick takes the selected entries off the quicklist.
func (e *Editor) dropQuick() {
	q, v := e.quick, e.view
	t := q.doc.text
	gone := map[int]bool{}
	for _, r := range v.sel.Ranges() {
		for line := t.Line(r.From()); line <= t.Line(max(r.From(), r.To()-1)); line++ {
			gone[line] = true
		}
	}
	first := t.Line(v.sel.Ranges()[0].From())
	q.drop(func(i int, _ *quickEntry) bool { return gone[i] })
	e.mode = Normal
	e.drawQuicklist(true)
	t = q.doc.text
	e.setSelection(v, edit.Select(0, edit.Point(t.LineStart(min(first, lastLine(t))))))
	if len(q.entries) == 0 {
		e.hideQuicklist(v)
		e.quick = nil
		e.say("the quicklist is empty")
	}
}

// drop takes entries off, and reports whether there were any to take.
func (q *quicklist) drop(gone func(i int, x *quickEntry) bool) bool {
	var kept []*quickEntry
	at := q.at
	for i, x := range q.entries {
		if !gone(i, x) {
			kept = append(kept, x)
		} else if i <= q.at {
			at-- // so that the next is still the next
		}
	}
	some := len(kept) < len(q.entries)
	q.entries, q.at = kept, at
	return some
}

// spans returns the colours of the rows: where a place is stands back.
func (q *quicklist) spans(from, to int) (out []syntax.Span) {
	t := q.doc.text
	for line := t.Line(from); line < len(q.entries); line++ {
		start := t.LineStart(line)
		if start >= to {
			break
		}
		if a, b := max(start, from), min(start+len(q.entries[line].row[0]), to); a < b {
			out = append(out, syntax.Span{From: a, To: b, Scope: "comment"})
		}
	}
	return out
}
