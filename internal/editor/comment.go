package editor

import (
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
)

// toggleComments makes the selected lines comments, or takes that away if all
// of them are. The marks line up, so that what is in the comment keeps its
// shape.
func (e *Editor) toggleComments() {
	d := e.view.doc
	t := d.text
	before, after := "#", ""
	if l := d.syntax.lang; l != nil {
		before, after = l.Comment()
	}

	all := true
	var selected []int
	common := "" // the indentation that all have
	for _, line := range e.selectedLines() {
		if blank(t, line) {
			continue
		}
		ws := leadingSpace(t, t.LineStart(line), t.LineEnd(line))
		if len(selected) == 0 {
			common = ws
		}
		for !strings.HasPrefix(ws, common) {
			common = common[:len(common)-1]
		}
		selected = append(selected, line)
		body := strings.TrimSpace(t.Text(t.LineStart(line), t.LineEnd(line)))
		all = all && len(body) >= len(before)+len(after) && strings.HasPrefix(body, before) && strings.HasSuffix(body, after)
	}

	var changes []edit.Change
	for _, line := range selected {
		start, end := t.LineStart(line), t.LineEnd(line)
		if !all {
			changes = append(changes, edit.Change{From: start + len(common), To: start + len(common), Text: before + " "})
			if after != "" {
				changes = append(changes, edit.Change{From: end, To: end, Text: " " + after})
			}
			continue
		}
		// Only the marks go, and whatever space there is around them stays.
		line := t.Text(start, end)
		body := strings.TrimSpace(line)
		from := start + strings.Index(line, body)
		last := from + len(body) - len(after)
		to := from + len(before)
		if to < last && t.Byte(to) == ' ' {
			to++
		}
		changes = append(changes, edit.Change{From: from, To: to})
		if after != "" {
			at := last
			if at > to && t.Byte(at-1) == ' ' {
				at--
			}
			changes = append(changes, edit.Change{From: at, To: last + len(after)})
		}
	}
	e.changeLines(changes)
	e.mode = Normal
}
