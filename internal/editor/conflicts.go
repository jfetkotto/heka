package editor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/text"
)

// conflicts are the places in a text that git could not merge. They are read from the
// text, so that they need no git, and come back when solving one is undone.
type conflicts struct {
	list    []diff.Conflict
	version int
	known   bool
	// git is what it says of the file, which can settle what the text does not, and told how
	// often that has changed.
	git  diff.Unmerged
	told int
}

// Conflicts returns what is yet to be solved in the document, in order.
func (d *Document) Conflicts() []diff.Conflict {
	if c := &d.conflicts; !c.known || c.version != d.version {
		c.list, c.version, c.known = nil, d.version, true
		if mayConflict(d.text, c.git.Mark(d.text.Len())) {
			c.list = diff.Conflicts(d.text.String(), c.git)
		}
	}
	return d.conflicts.list
}

// tellConflicts takes in what git says of a file that it could not merge.
func (d *Document) tellConflicts(u diff.Unmerged) {
	if c := &d.conflicts; c.git != u {
		c.git, c.known = u, false
		c.told++
	}
}

// unmerged asks git about a file with conflicts.
func unmerged(ctx context.Context, f *git.File) (diff.Unmerged, error) {
	s, err := f.Sides(ctx)
	return diff.Unmerged{Size: f.MarkSize(ctx), Ours: s.Ours.Text, Theirs: s.Theirs.Text}, err
}

// stillMarked reports whether a text of a file has marks of conflicts left.
func stillMarked(ctx context.Context, f *git.File, s string) bool {
	return diff.Marked(s, diff.Unmerged{Size: f.MarkSize(ctx)})
}

// mayConflict reports whether there is anything in a text like the mark that starts a
// conflict. It is asked after each change, and to make one string of a large text would take
// longer.
func mayConflict(t text.Rope, mark string) bool {
	if mark == "" {
		return false
	}
	run := 0 // of those at the end of the piece before
	for s := range t.Chunks(0, t.Len()) {
		if strings.Contains(s, mark) {
			return true
		}
		n := 0
		for n < len(s) && s[n] == '<' {
			n++
		}
		if run+n >= len(mark) {
			return true
		}
		if n < len(s) {
			run = len(s) - len(strings.TrimRight(s, "<"))
		} else {
			run += n
		}
	}
	return false
}

// ConflictPart is what a line is in a conflict.
type ConflictPart int

const (
	ConflictMark ConflictPart = iota + 1
	ConflictOurs
	ConflictBase
	ConflictTheirs
)

// ConflictAt returns what a line is, or 0 if it is in no conflict.
func (d *Document) ConflictAt(line int) ConflictPart {
	list := d.Conflicts()
	i, _ := slices.BinarySearchFunc(list, line, func(c diff.Conflict, line int) int { return c.End - line })
	if i == len(list) || line < list[i].Start {
		return 0
	}
	switch c := list[i]; {
	case line == c.Start || line == c.Base || line == c.Mid || line == c.End:
		return ConflictMark
	case line < c.Base:
		return ConflictOurs
	case line < c.Mid:
		return ConflictBase
	}
	return ConflictTheirs
}

// sides are what to keep of a conflict.
type sides struct{ ours, theirs bool }

var errNoConflicts = errors.New("there are no conflicts in this file")

// solve keeps some sides of the selected conflicts, and takes the rest of them out with
// the marks.
func (e *Editor) solve(keep sides) error {
	if e.mode == Select {
		e.mode = Normal
	}
	v := e.view.merged()
	d := v.doc
	if len(d.Conflicts()) == 0 {
		return errNoConflicts
	}
	if d.fixed {
		return errFixed
	}
	var changes []edit.Change
	unsure := false
	for _, c := range e.selectedConflicts() {
		if c.Unsure && keep != (sides{}) {
			unsure = true // and to take a guess could lose some of what is to be kept
			continue
		}
		// Only what goes is changed, for the cursor and marks to stay in what is kept.
		drop := func(from, to int) { // lines, without the last
			changes = append(changes, edit.Change{From: d.text.LineStart(from), To: d.text.LineStart(to)})
		}
		switch {
		case keep.ours && keep.theirs:
			drop(c.Start, c.Start+1)
			drop(c.Base, c.Mid+1)
			drop(c.End, c.End+1)
		case keep.ours:
			drop(c.Start, c.Start+1)
			drop(c.Base, c.End+1)
		case keep.theirs:
			drop(c.Start, c.Mid+1)
			drop(c.End, c.End+1)
		default:
			drop(c.Start, c.End+1)
		}
	}
	switch {
	case len(changes) == 0 && unsure:
		return errors.New("more than one line here could be the middle, and git does not say which: solve this one by hand")
	case len(changes) == 0:
		return errors.New("there is no conflict here: ] x goes to the next one")
	}
	e.changeIn(v, changes)
	if n := len(d.Conflicts()); n > 0 {
		e.say("%s left", countedConflicts(n))
	} else if d == e.toSolve {
		e.say("no conflicts left: :wq gives it back to git")
	} else if f := d.git.file; f != nil && f.Conflict {
		e.say("no conflicts left: space g s stages the file")
	} else {
		e.say("no conflicts left")
	}
	return nil
}

func countedConflicts(n int) string {
	if n == 1 {
		return "1 conflict"
	}
	return fmt.Sprintf("%d conflicts", n)
}

// gotoConflict goes to the start of the next conflict, or of the one before.
func (e *Editor) gotoConflict(back bool) {
	v := e.view
	main := v.merged()
	if main != v {
		v.compared.align()
	}
	list := main.doc.Conflicts()
	if len(list) == 0 {
		e.fail(errNoConflicts)
		return
	}
	var starts []int
	for i, c := range list {
		if main == v {
			starts = append(starts, c.Start)
		} else {
			starts = append(starts, min(v.compared.column(v).blocks[i][0], lastLine(v.doc.text)))
		}
	}
	e.gotoStart(starts, back, "conflict")
}

// forConflicts are the commands that only do something where there are conflicts.
var forConflicts = map[string]bool{
	"goto_next_conflict": true, "goto_prev_conflict": true, "take_ours": true, "take_theirs": true, "take_both": true, "take_neither": true,
}
