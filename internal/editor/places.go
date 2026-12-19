package editor

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/jfetkotto/heka/internal/edit"
)

// place is somewhere to go back to. While its document is open it moves with
// what it is on. After that it has the file, and what was on the line, as the
// file can be another by the time it is opened again.
type place struct {
	at   edit.Range
	doc  *Document // or nil
	path string    // the rest is only set without doc
	line int
	text string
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
	return p.doc.text.Line(p.at.From())
}

// in returns where the place is in a document that was read again.
func (p *place) in(d *Document) edit.Range {
	if p.doc != nil {
		return p.at
	}
	n := d.text.Len()
	if p.at.To() <= n && lineText(d, d.text.Line(p.at.From())) == p.text {
		return p.at
	}
	return edit.Point(d.text.LineStart(min(p.line, lastLine(d.text))))
}

func lineText(d *Document, line int) string {
	return d.text.Text(d.text.LineStart(line), d.text.LineEnd(line))
}

// String returns it as it is listed.
func (p *place) String() string {
	name, line := "", p.text
	if p.doc != nil {
		name, line = p.doc.Name(), lineText(p.doc, p.row())
	} else {
		name = (&Document{path: p.path}).Name()
	}
	if len(line) > 400 {
		line = strings.ToValidUTF8(line[:400], "") // more cannot be seen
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
}

// movePlaces keeps the places in a document on what they are on.
func (e *Editor) movePlaces(d *Document, c edit.ChangeSet) {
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
		return
	}
	e.places(func(p *place) {
		if p.doc == d {
			p.line = p.row()
			p.text, p.path, p.doc = lineText(d, p.line), d.path, nil
		}
	})
}

// findPlaces gives a document that was opened the places that are in it.
func (e *Editor) findPlaces(d *Document) {
	e.places(func(p *place) {
		if p.doc == nil && p.path == d.path {
			p.at, p.doc = p.in(d), d
		}
	})
}

// jump does something that can go far, and if it does remembers where that was
// from. Going to another document does so by itself.
func (e *Editor) jump(f func()) {
	v, from := e.view, e.here()
	f()
	if e.view == v && v.doc == from.doc && !from.near(e.here()) {
		v.jumps.push(from)
	}
}

// goTo shows a place.
func (e *Editor) goTo(p *place) error {
	if p.doc == nil {
		// Opening a file that is gone would begin a new one.
		if _, err := os.Stat(p.path); err != nil {
			return err
		}
		if err := e.Open(p.path); err != nil {
			return err
		}
	} else {
		e.show(p.doc)
	}
	v := e.view
	e.mode = Normal
	e.setSelection(v, edit.Select(0, p.in(v.doc)))
	if line := p.row(); line < v.top || line >= v.top+v.height {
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
		e.say("there is nowhere to go back to")
	default:
		e.say("there is nowhere to go forward to")
	}
}

// ClearJumps forgets where the view has been.
func (e *Editor) ClearJumps() { e.view.jumps = jumps{} }

func (e *Editor) setMark(name rune) {
	if !unicode.IsGraphic(name) || unicode.IsSpace(name) {
		e.fail(errors.New("a mark is a character that can be seen"))
		return
	}
	e.marks[name] = e.here()
	e.say("marked as %c", name)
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
// or none.
func (e *Editor) pickPlace(title string, places []*place, labels []string, goTo func(*place) error, remove func(*place)) {
	p := &Picker{Title: title + " (ctrl-x removes)"}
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
		if as != openHere {
			if err := e.splitView(as == openBeside); err != nil {
				return err
			}
		}
		return goTo(places[item])
	}
	p.remove = func(item int) {
		remove(places[item])
		places = slices.Delete(places, item, item+1)
	}
	e.openPicker(p)
}

func (e *Editor) pickJump() {
	list := slices.Clone(e.view.jumps.list)
	if len(list) == 0 {
		e.say("there are no jumps yet")
		return
	}
	slices.Reverse(list) // the last is the most likely
	from := e.view
	e.pickPlace("Jumps", list, nil, func(p *place) error {
		// If it is for a split, that has a copy of the list.
		return e.goToJump(slices.Index(from.jumps.list, p))
	}, func(p *place) {
		from.jumps.remove(slices.Index(from.jumps.list, p))
	})
}

func (e *Editor) pickMark() {
	var names []rune
	for name := range e.marks {
		names = append(names, name)
	}
	if len(names) == 0 {
		e.say("there are no marks yet")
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
				delete(e.marks, name)
			}
		}
	})
}
