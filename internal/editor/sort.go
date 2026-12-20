package editor

import (
	"errors"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// sort puts the selected lines in order, those of each selection by themselves. If
// there are several selections, and each is in one line, it is their texts that
// change places.
func (e *Editor) sort(reverse bool) error {
	order := strings.Compare
	if reverse {
		order = func(a, b string) int { return strings.Compare(b, a) }
	}
	t, ranges := e.view.doc.text, e.view.sel.Ranges()
	byLine := slices.ContainsFunc(ranges, func(r edit.Range) bool {
		first, last := lines(t, r)
		return first < last
	})
	switch {
	case byLine:
		e.sortLines(order)
	case len(ranges) > 1:
		e.sortSelections(order)
	default:
		return errors.New("select the lines to sort, or several texts")
	}
	return nil
}

func (e *Editor) sortLines(order func(a, b string) int) {
	e.transform(func(t text.Rope, r edit.Range) edit.Range { return directed(linesOf(t, r), r) })
	v, t := e.view, e.view.doc.text
	var changes []edit.Change
	for _, r := range v.sel.Ranges() {
		first, last := lines(t, r)
		// The line ends stay where they are, as the last line can be without one.
		var all []string
		for line := first; line <= last; line++ {
			all = append(all, t.Text(t.LineStart(line), t.LineEnd(line)))
		}
		sorted := slices.Clone(all)
		slices.SortStableFunc(sorted, order)
		for i, s := range sorted {
			if s != all[i] {
				changes = append(changes, edit.Change{From: t.LineStart(first + i), To: t.LineEnd(first + i), Text: s})
			}
		}
	}
	e.applySorted(changes, v.sel) // each range is as long as it was
}

func (e *Editor) sortSelections(order func(a, b string) int) {
	v, t := e.view, e.view.doc.text
	ranges := v.sel.Ranges()
	all := make([]string, len(ranges))
	changes := make([]edit.Change, len(ranges))
	for i, r := range ranges {
		// Not with the end of the line, which the last one can be without.
		from, to := r.From(), r.To()
		all[i] = t.Text(from, min(to, max(from, t.LineEnd(t.Line(from)))))
		changes[i] = edit.Change{From: from, To: from + len(all[i])}
	}
	sorted := slices.Clone(all)
	slices.SortStableFunc(sorted, order)
	if slices.Equal(all, sorted) {
		changes = nil
	}
	after := make([]edit.Range, len(ranges))
	moved := 0
	for i, r := range ranges {
		grown := len(sorted[i]) - len(all[i])
		after[i] = directed(edit.Range{Anchor: r.From() + moved, Head: r.To() + moved + grown}, r)
		moved += grown
		if changes != nil {
			changes[i].Text = sorted[i]
		}
	}
	e.applySorted(changes, edit.Select(v.sel.PrimaryIndex(), after...))
}

func (e *Editor) applySorted(changes []edit.Change, sel edit.Selection) {
	if len(changes) == 0 {
		e.say("it is in order already")
		return
	}
	c, err := edit.NewChangeSet(e.view.doc.text.Len(), changes...)
	if err != nil {
		e.fail(err)
		return
	}
	e.apply(c, sel)
	e.mode = Normal
}
