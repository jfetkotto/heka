package editor

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

const (
	diffContext = 3    // lines that are the same, around each change
	maxDiff     = 1000 // lines, which is more than fits on any screen
)

// DiffLine is a line of the difference between two texts.
type DiffLine struct {
	Kind DiffKind
	// Number is which line of the first text it is, from 0. There is none for
	// one that was added.
	Number int
	Text   string
}

type DiffKind uint8

const (
	DiffSame DiffKind = iota
	DiffAdded
	DiffRemoved
	DiffGap  // some lines that are the same are left out here
	DiffNote // of neither text, but about them
)

// pickUndo has one of all the states that the document has been in chosen, the
// latest first, and goes to it.
func (e *Editor) pickUndo() {
	d := e.view.doc
	h := &d.history
	if h.Len() == 0 {
		e.fail(errors.New("there have been no changes"))
		return
	}
	p := &Picker{Title: "Undo tree", again: e.pickUndo}
	now, last := e.now(), h.Len() // there can be more of them while the list is open
	var parents [][]int           // as items
	for n := h.Len(); n >= 0; n-- {
		what, parent, details := "(the beginning)", []int(nil), []string(nil)
		if n == h.At() {
			details = append(details, "here")
		}
		if n == h.Saved() && d.path != "" {
			details = append(details, "saved")
		}
		if n > 0 {
			r := h.Revision(n)
			what, parent = summary(r), []int{h.Len() - r.Parent}
			details = append(details, age(now.Sub(r.Time)))
		}
		p.items, p.details = append(p.items, what), append(p.details, strings.Join(details, ", "))
		parents = append(parents, parent)
	}
	p.graph = graph(parents, h.Len()-h.At())
	p.tabs = func(int) int { return d.TabWidth() }
	diffs := map[int][]DiffLine{}
	p.diff = func(item int) []DiffLine {
		lines, ok := diffs[item]
		if !ok {
			if t, moves := h.To(last - item); moves {
				lines = diffLines(d.text, t.Changes)
			}
			diffs[item] = lines
		}
		return lines
	}
	p.accept = func(item int, _ openAs) error {
		if e.view.doc != d {
			return errClosed(d)
		}
		e.travelTo(last - item)
		if e.mode == Select {
			e.mode = Normal
		}
		return nil
	}
	e.openPicker(p)
	p.chosen = h.Len() - h.At()
}

// summary says what a revision did in a few words, for one to know it by.
func summary(r edit.Revision) string {
	var parts []string
	if r.Removed != "" {
		parts = append(parts, "-"+gist(r.Removed))
	}
	if r.Added != "" {
		parts = append(parts, "+"+gist(r.Added))
	}
	out := strings.Join(parts, " ")
	if r.Places > 1 {
		out += fmt.Sprintf(" (%d places)", r.Places)
	}
	return out
}

// gist returns the first line of s that says something.
func gist(s string) string {
	const look, most = 1000, 60
	more := len(s) > look
	if more {
		s = strings.ToValidUTF8(s[:look], "")
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		if strings.Contains(s, "\n") {
			return "(line break)"
		}
		return "(space)"
	}
	line, _, cut := strings.Cut(trimmed, "\n")
	line = strings.Join(strings.Fields(line), " ")
	if r := []rune(line); len(r) > most {
		line, cut = string(r[:most]), true
	}
	if cut || more {
		line += "…"
	}
	return line
}

// age returns how long ago something was, in the largest unit that fits.
func age(d time.Duration) string {
	const day = 24 * time.Hour
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", max(int(d/time.Second), 0))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < day:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	}
	switch days := int(d / day); {
	case days < 60:
		return fmt.Sprintf("%dd ago", days)
	case days < 2*365:
		return fmt.Sprintf("%d months ago", days/30)
	default:
		return fmt.Sprintf("%d years ago", days/365)
	}
}

// graph draws how items hang together beside them, one row for each. parents has those
// that each comes from, which are further down, and here is the item that is in effect.
func graph(parents [][]int, here int) []string {
	// Beyond this many branches side by side the rest is cut off, as there has
	// to be room for what the items say.
	const most = 8
	var out []string
	var lanes []int // what each column leads down to, or -1 if it is free
	for item, from := range parents {
		at := slices.Index(lanes, item)
		if at < 0 { // the end of a branch
			if at = slices.Index(lanes, -1); at < 0 {
				at = len(lanes)
				lanes = append(lanes, -1)
			}
		}
		above := slices.Clone(lanes)
		first, last := at, at // of the columns that this row joins
		for i, to := range lanes {
			if to == item {
				last, lanes[i] = i, -1
			}
		}
		for k, parent := range from {
			i := at
			if k > 0 { // a merge, which has a column for each of the others
				if i = slices.Index(lanes, parent); i < 0 {
					i = at + 1 // those before it are for the branch it is on
					for i < len(lanes) && lanes[i] >= 0 {
						i++
					}
				}
			}
			if i == len(lanes) {
				lanes, above = append(lanes, -1), append(above, -1)
			}
			lanes[i] = parent
			first, last = min(first, i), max(last, i)
		}

		var row strings.Builder
		for i := range lanes[:min(len(lanes), most)] {
			cell, line := " ", " "
			if i >= first && i < last {
				line = "─"
			}
			up, down, left, right := above[i] >= 0, lanes[i] >= 0, i > first && i <= last, i >= first && i < last
			switch {
			case i == at && item == here:
				cell = "●"
			case i == at:
				cell = "○"
			case up && down && left && right:
				cell = "┼"
			case up && down && left:
				cell = "┤"
			case up && down && right:
				cell = "├"
			case up && down:
				cell = "│"
			case up && left && right:
				cell = "┴"
			case up:
				cell = "╯"
			case down && left && right:
				cell = "┬"
			case down:
				cell = "╮"
			case left:
				cell = "─"
			}
			row.WriteString(cell + line)
		}
		out = append(out, row.String())
		for len(lanes) > 0 && lanes[len(lanes)-1] < 0 {
			lanes = lanes[:len(lanes)-1]
		}
	}
	return out
}

// diffLines returns what c does to a text, by whole lines.
func diffLines(old text.Rope, c edit.ChangeSet) []DiffLine {
	// hunk is some lines of the old text, and those of the new in their place.
	// to is the line after the last.
	type hunk struct{ from, to, newFrom, newTo int }
	var hunks []hunk
	fresh := c.Apply(old)
	for ch, at := range c.Changes() {
		h := hunk{old.Line(ch.From), old.Line(ch.To) + 1, fresh.Line(at), fresh.Line(at+len(ch.Text)) + 1}
		if n := len(hunks); n > 0 && h.from < hunks[n-1].to {
			hunks[n-1].to, hunks[n-1].newTo = h.to, h.newTo
			continue
		}
		hunks = append(hunks, h)
	}

	var out []DiffLine
	add := func(kind DiffKind, t text.Rope, from, to int) {
		for n := from; n < to && len(out) < maxDiff; n++ {
			start, end := t.LineStart(n), t.LineEnd(n)
			if n > 0 && start == t.Len() {
				return // what follows the last line end is not a line
			}
			out = append(out, DiffLine{kind, n, t.Text(start, end)})
		}
	}
	line := func(t text.Rope, n int) string { return t.Text(t.LineStart(n), t.LineStart(n+1)) }
	shown := 0 // the line of the old text that is next
	for _, h := range hunks {
		// Changes are by the byte, and most leave some of the lines as they were.
		for h.from < h.to && h.newFrom < h.newTo && line(old, h.from) == line(fresh, h.newFrom) {
			h.from++
			h.newFrom++
		}
		for h.from < h.to && h.newFrom < h.newTo && line(old, h.to-1) == line(fresh, h.newTo-1) {
			h.to--
			h.newTo--
		}
		if h.from == h.to && h.newFrom == h.newTo {
			continue
		}
		if len(out) > 0 {
			end := min(shown+diffContext, h.from)
			add(DiffSame, old, shown, end)
			shown = end
		}
		if from := h.from - diffContext; from > shown {
			out = append(out, DiffLine{Kind: DiffGap})
			shown = from
		}
		add(DiffSame, old, shown, h.from)
		add(DiffRemoved, old, h.from, h.to)
		add(DiffAdded, fresh, h.newFrom, h.newTo)
		shown = h.to
		if len(out) >= maxDiff {
			return out
		}
	}
	if len(out) > 0 {
		add(DiffSame, old, shown, min(shown+diffContext, old.Lines()))
	}
	return out
}
