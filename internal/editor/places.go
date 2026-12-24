package editor

import (
	"errors"
	"fmt"
	"hash/maphash"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/picker"
	"github.com/jfetkotto/heka/internal/state"
	"github.com/jfetkotto/heka/internal/text"
)

// place is somewhere to go back to. While its document is open it moves with
// what it is on. After that it has the file, and what was on the line, as the
// file can be another by the time it is opened again.
type place struct {
	at     edit.Range
	doc    *Document // or nil
	path   string    // the rest is only set without doc
	line   int
	col    int       // in bytes
	size   int       // how much of the line it is, or 0
	text   string    // or "" if it is not known
	set    time.Time // for a mark, when that was
	unkept bool      // set for a mark that is not kept for the next session
}

// maxJumps is how many places a view remembers.
const maxJumps = 100

// jumps are the places that a view was at before it went far, the oldest
// first. at is which of them the view is at, or past the last if it has gone
// on from there.
type jumps struct {
	list []*place
	at   int
}

// clone returns a copy for another view. Places change, so it has its own.
func (j jumps) clone() jumps {
	list := make([]*place, len(j.list))
	for i, p := range j.list {
		c := *p
		list[i] = &c
	}
	return jumps{list, j.at}
}

func (j *jumps) remove(i int) {
	j.list = slices.Delete(j.list, i, i+1)
	if j.at > i {
		j.at--
	}
}

// push adds a place. What was gone back from is dropped, as it is when
// something is typed after undoing.
func (j *jumps) push(p *place) {
	j.list = j.list[:min(j.at, len(j.list))]
	if n := len(j.list); n > 0 && j.list[n-1].near(p) {
		n--
		j.list = j.list[:n]
	}
	j.list = append(j.list, p)
	if over := len(j.list) - maxJumps; over > 0 {
		j.list = slices.Delete(j.list, 0, over)
	}
	j.at = len(j.list)
}

// near reports whether two places are on one line, where going from one to
// the other is no jump.
func (p *place) near(o *place) bool {
	return p.doc != nil && p.doc == o.doc && p.row() == o.row()
}

// row returns the line it is on.
func (p *place) row() int {
	if p.doc == nil {
		return p.line
	}
	return p.doc.text.Line(p.at.Cursor(p.doc.text))
}

// in returns where the place is in a document that was read again.
func (p *place) in(d *Document) edit.Range {
	if p.doc != nil {
		return p.at
	}
	t := d.text
	line := p.findLine(d)
	at := min(t.LineStart(line)+p.col, t.LineEnd(line))
	if p.size > 0 && lineText(d, line) == p.text {
		return edit.Range{Anchor: at, Head: min(at+p.size, t.LineEnd(line))}
	}
	return edit.Point(t.PrevGrapheme(t.NextGrapheme(at))) // the line can be another
}

// findLine returns the line with the text that it was on, which can have moved
// if something else changed the file. Of several it is the nearest. If there
// is none, the number is all there is to go by.
func (p *place) findLine(d *Document) int {
	last := lastLine(d.text)
	if strings.TrimSpace(p.text) == "" || 0 <= p.line && p.line <= last && lineText(d, p.line) == p.text {
		return min(p.line, last)
	}
	const far = 2000 // lines, as each has to be looked at
	sum := maphash.String(lineSeed, p.text)
	for by := 1; by < far; by++ {
		for _, line := range []int{p.line - by, p.line + by} {
			if line >= 0 && line <= last && d.lineSum(line) == sum && lineText(d, line) == p.text {
				return line
			}
		}
	}
	return min(p.line, last)
}

// lineSums has a number for what is on each line of a text, in parts of so many lines. A file can
// have thousands of places in it, and each is looked for in many lines if it has changed.
type lineSums struct {
	text  text.Rope
	parts [][]uint64 // or nil for one that was not needed yet
}

const linesInPart = 500

var lineSeed = maphash.MakeSeed()

// lineSum returns the number for a line, which is the same for all with the same text.
func (d *Document) lineSum(line int) uint64 {
	s := &d.lineSums
	if s.parts == nil || s.text != d.text {
		*s = lineSums{d.text, make([][]uint64, d.text.Lines()/linesInPart+1)}
	}
	part := &s.parts[line/linesInPart]
	if *part == nil {
		first := line / linesInPart * linesInPart
		for i := first; i < min(first+linesInPart, d.text.Lines()); i++ {
			*part = append(*part, maphash.String(lineSeed, lineText(d, i)))
		}
	}
	return (*part)[line%linesInPart]
}

// lineText returns a line, or as much of it as tells it from others.
func lineText(d *Document, line int) string {
	const enough = picker.MaxText + utf8.UTFMax // to see where the last character ends
	start := d.text.LineStart(line)
	return picker.Start(d.text.Text(start, min(d.text.LineEnd(line), start+enough)))
}

// String returns it as it is listed.
func (p *place) String() string {
	name, line := "", p.text
	if p.doc != nil {
		name, line = p.doc.Name(), lineText(p.doc, p.row())
	} else {
		name = (&Document{path: p.path}).Name()
	}
	return fmt.Sprintf("%s:%d  %s", name, p.row()+1, strings.ReplaceAll(strings.TrimSpace(line), "\t", " "))
}

// here returns the place that the view is at.
func (e *Editor) here() *place { return &place{doc: e.view.doc, at: e.view.sel.Primary()} }

// places calls f for every place there is.
func (e *Editor) places(f func(*place)) {
	for _, p := range e.marks {
		f(p)
	}
	for _, v := range e.views {
		for _, p := range v.jumps.list {
			f(p)
		}
	}
	if e.quick != nil {
		for _, x := range e.quick.entries {
			f(x.place)
		}
	}
	for _, p := range e.lists() {
		for _, x := range p.places {
			f(x)
		}
	}
}

// lists returns the picker that is open, and the one to come back to.
func (e *Editor) lists() (out []*Picker) {
	for _, p := range []*Picker{e.picker, e.lastPicker} {
		if p != nil && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// movePlaces keeps the places in a document on what they are on.
func (e *Editor) movePlaces(d *Document, c edit.ChangeSet) {
	if e.prompt != nil {
		e.prompt.before.change(d, func(s edit.Selection) edit.Selection { return s.Map(c) })
	}
	e.places(func(p *place) {
		if p.doc == d {
			p.at = edit.Select(0, p.at).Map(c).Primary()
		}
	})
}

// leavePlaces makes the places in a document that is closed do without it.
// Without a file there is nothing to go back to.
func (e *Editor) leavePlaces(d *Document) {
	if d.path == "" {
		for name, p := range e.marks {
			if p.doc == d {
				delete(e.marks, name)
			}
		}
		for _, v := range e.views {
			for i := len(v.jumps.list) - 1; i >= 0; i-- {
				if v.jumps.list[i].doc == d {
					v.jumps.remove(i)
				}
			}
		}
		if q := e.quick; q != nil && q.drop(func(_ int, x *quickEntry) bool { return x.doc == d }) {
			e.drawQuicklist(true)
		}
		return
	}
	e.places(func(p *place) {
		if p.doc == d {
			p.leave()
		}
	})
}

// leave makes it do without its document.
func (p *place) leave() {
	d := p.doc
	if d.hex != nil { // what is kept is where it is in the text
		p.at, d = edit.Point(d.hex.textAt(d, p.at.Cursor(d.text))), &Document{path: d.path, text: d.hex.side.text}
		p.doc = d
	}
	p.line = p.row()
	p.col = p.at.Cursor(d.text) - d.text.LineStart(p.line)
	if p.size > 0 {
		p.line = d.text.Line(p.at.From())
		p.col, p.size = p.at.From()-d.text.LineStart(p.line), p.at.Len()
	}
	p.text, p.path, p.doc = lineText(d, p.line), d.path, nil
}

// findPlaces gives a document that was opened the places that are in it.
func (e *Editor) findPlaces(d *Document) {
	e.places(func(p *place) {
		if p.doc == nil && p.path == d.path {
			p.at, p.doc = p.in(d), d
		}
	})
	for _, p := range e.lists() {
		if p.pinned != nil {
			p.pinned(d)
		}
	}
}

// errNoPlaces is returned for a place in a panel. What that shows is made anew all the time,
// and would take the place of a file for somebody who came back to it.
var errNoPlaces = errors.New("marks and jumps are for files, and this is a list of some")

// jump does something that can go far, and if it does remembers where that was
// from. Going to another document does so by itself.
func (e *Editor) jump(f func()) {
	v, from := e.view, e.here()
	f()
	if e.view == v && v.doc == from.doc && !v.isPanel() && !from.near(e.here()) {
		v.jumps.push(from)
	}
}

// saveJump remembers where the view is.
func (e *Editor) saveJump() {
	if e.view.isPanel() {
		e.fail(errNoPlaces)
		return
	}
	e.view.jumps.push(e.here())
	e.say("added to the jumps")
}

// goTo shows a place.
func (e *Editor) goTo(p *place) error {
	if p.doc == nil {
		// Opening a file that is gone would begin a new one.
		if _, err := os.Stat(p.path); err != nil {
			return err
		}
		if err := e.Open(e.asOpened(p.path)); err != nil {
			return err
		}
	} else {
		e.show(p.doc)
	}
	v := e.view
	e.mode = Normal
	e.setSelection(v, edit.Select(0, p.in(v.doc)))
	e.openAtCursors(v)
	if row, _ := v.at(e.cursor(v)); row < 0 || row >= v.height {
		v.follow(e.cursor(v))
		e.align(v.height / 2)
	}
	return nil
}

// goToJump goes to a place in the list, and leaves the list as it is.
func (e *Editor) goToJump(i int) error {
	j := &e.view.jumps
	if j.at >= len(j.list) {
		// Only from the end is there no way back yet.
		if here := e.here(); len(j.list) == 0 || !j.list[len(j.list)-1].near(here) {
			j.list = append(j.list, here)
		}
	}
	e.going = true
	err := e.goTo(j.list[i])
	e.going = false
	if err == nil {
		j.at = i
	}
	return err
}

// goBack goes back in the list of jumps, or forward if by is less than 0.
func (e *Editor) goBack(by int) {
	step, n := 1, by
	if by < 0 {
		step, n = -1, -by
	}
	j := &e.view.jumps
	here := e.here()
	to := -1
	for i := min(j.at, len(j.list)) - step; i >= 0 && i < len(j.list) && n > 0; i -= step {
		if !j.list[i].near(here) {
			to, n = i, n-1
		}
	}
	switch {
	case to >= 0:
		e.fail(e.goToJump(to))
	case step > 0:
		e.miss("there is nowhere to go back to")
	default:
		e.miss("there is nowhere to go forward to")
	}
}

// ClearJumps forgets where the view has been.
func (e *Editor) ClearJumps() { e.view.jumps = jumps{} }

func (e *Editor) setMark(name rune) {
	if !unicode.IsGraphic(name) || unicode.IsSpace(name) {
		e.fail(errors.New("a mark is a character that can be seen"))
		return
	}
	if e.view.isPanel() {
		e.fail(errNoPlaces)
		return
	}
	if e.marks[name] != nil {
		e.removeMark(name) // it may be kept where the new one is not
	}
	p := e.here()
	p.set = e.now()
	e.marks[name] = p
	m, ok := e.keptMark(name, p)
	if ok {
		e.store.SetMark(m)
	}
	p.unkept = !ok
	e.say("marked as %c", name)
}

// keptMark returns a mark as it is kept for the next session. ok is false if it
// is not to be.
func (e *Editor) keptMark(name rune, p *place) (m state.Mark, ok bool) {
	q := *p
	if q.doc != nil {
		q.leave()
	}
	if e.store == nil || q.path == "" || ownState(q.path) {
		return m, false
	}
	if !e.options.PersistentUndo {
		q.text = "" // no text of the files is to be kept
	}
	return state.Mark{Name: string(name), Path: q.path, Line: q.line, Column: q.col, Text: q.text, Set: q.set}, true
}

// keepMarks keeps where the marks in a document are, once that is what is in
// the file too.
func (e *Editor) keepMarks(d *Document) {
	for name, p := range e.marks {
		if p.doc != d {
			continue
		}
		m, ok := e.keptMark(name, p)
		switch {
		case !ok:
		case p.unkept:
			e.store.SetMark(m) // the document has only now got a file
		default:
			e.store.MoveMark(m)
		}
		p.unkept = p.unkept && !ok
	}
}

// loadMarks takes in the marks of earlier sessions.
func (e *Editor) loadMarks() {
	for _, m := range e.store.Marks() {
		for _, name := range m.Name { // which is one
			e.marks[name] = &place{path: m.Path, line: max(m.Line, 0), col: max(m.Column, 0), text: m.Text, set: m.Set}
		}
	}
}

// Marks returns the names of the marks in a document, by line. Of several on
// one line it is the one that was set last.
func (e *Editor) Marks(d *Document) map[int]rune {
	var out map[int]rune
	for name, p := range e.marks {
		if p.doc != d {
			continue
		}
		if out == nil {
			out = map[int]rune{}
		}
		row := p.row()
		if o, ok := out[row]; !ok || e.marks[o].set.Before(p.set) {
			out[row] = name
		}
	}
	return out
}

func (e *Editor) removeMark(name rune) {
	if m, ok := e.keptMark(name, e.marks[name]); ok {
		e.store.RemoveMark(m)
	}
	delete(e.marks, name)
}

// removeMarkHere removes the mark on the line of the cursor. Of several it is
// the one that shows, which was set last.
func (e *Editor) removeMarkHere() {
	name, ok := e.Marks(e.view.doc)[e.here().row()]
	if !ok {
		e.say("there is no mark on this line")
		return
	}
	e.removeMark(name)
	e.say("mark %c removed", name)
}

func (e *Editor) goToMark(name rune) {
	p := e.marks[name]
	if p == nil {
		e.fail(fmt.Errorf("there is no mark %q", name))
		return
	}
	e.jump(func() { e.fail(e.goTo(p)) })
}

// pickPlace has one of some places chosen. They are listed with a label each,
// or none. remove and again are nil if they are not a list that the user keeps.
func (e *Editor) pickPlace(title string, places []*place, labels []string, goTo func(*place) error, remove func(*place), again func()) {
	p := &Picker{Title: title, again: again}
	if again == nil {
		p.lasts, p.places = true, places
	}
	for i, pl := range places {
		item := pl.String()
		if labels != nil {
			item = labels[i] + "  " + item
		}
		p.items = append(p.items, item)
	}
	p.source = func(item int) (*Document, string) {
		if d := places[item].doc; d != nil {
			return d, ""
		}
		return e.docOrPath(places[item].path)
	}
	p.reveal = func(d *Document, item int) edit.Range { return places[item].in(d) }
	p.accept = func(item int, as openAs) error {
		return e.splitAnd(as, func() error { return goTo(places[item]) })
	}
	p.at = func(item int) (*place, string) { return places[item], "" }
	if remove != nil {
		p.Title += " (ctrl-x: remove)"
		p.remove = func(item int) {
			remove(places[item])
			places = slices.Delete(places, item, item+1)
		}
	}
	e.openPicker(p)
}

func (e *Editor) pickJump() {
	list := slices.Clone(e.view.jumps.list)
	if len(list) == 0 {
		e.miss("there are no jumps yet")
		return
	}
	slices.Reverse(list) // the last is the most likely
	from := e.view
	e.pickPlace("Jumps", list, nil, func(p *place) error {
		// If it is for a split, that has a copy of the list.
		return e.goToJump(slices.Index(from.jumps.list, p))
	}, func(p *place) {
		from.jumps.remove(slices.Index(from.jumps.list, p))
	}, e.pickJump)
}

func (e *Editor) pickMark() {
	var names []rune
	for name := range e.marks {
		names = append(names, name)
	}
	if len(names) == 0 {
		e.miss("there are no marks yet")
		return
	}
	slices.Sort(names)
	var list []*place
	var labels []string
	for _, name := range names {
		list, labels = append(list, e.marks[name]), append(labels, string(name))
	}
	e.pickPlace("Marks", list, labels, func(p *place) error {
		var err error
		e.jump(func() { err = e.goTo(p) })
		return err
	}, func(p *place) {
		for name, m := range e.marks {
			if m == p {
				e.removeMark(name)
			}
		}
	}, e.pickMark)
}
