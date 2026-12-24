package editor

import (
	"errors"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

const inOrder = "it is in order already"

// sort puts the selected lines in order, those of each selection by themselves. If
// there are several selections, and each is in one line, it is their texts that
// change places.
func (e *Editor) sort(reverse bool) error {
	if e.view.doc.hex != nil {
		return errInHex
	}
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
	e.reorder(changes, v.sel, inOrder) // each range is as long as it was
}

func (e *Editor) sortSelections(order func(a, b string) int) {
	e.permute(func(all []string) { slices.SortStableFunc(all, order) }, 0, inOrder)
}

// rotateContents moves the text of each selection to the one n further on, and those
// at the end to the start. The primary selection goes with its text.
func (e *Editor) rotateContents(n int) {
	k := e.view.sel.Len()
	if k < 2 {
		e.miss("select several texts to have them change places")
		return
	}
	n = (n%k + k) % k
	e.permute(func(all []string) { copy(all, slices.Concat(all[k-n:], all[:k-n])) }, n, "the selected texts are all the same")
}

// permute has the texts of the selections change places. The primary one is then n
// further on. same is what to say if that changes nothing.
func (e *Editor) permute(f func([]string), n int, same string) {
	v, t := e.view, e.view.doc.text
	ranges := v.sel.Ranges()
	all := make([]string, len(ranges))
	ends := make([]int, len(ranges))
	for i, r := range ranges {
		// Not with the end of the last line, which can be without one.
		_, last := lines(t, r)
		ends[i] = max(r.From(), min(r.To(), t.LineEnd(last)))
		all[i] = t.Text(r.From(), ends[i])
	}
	moved := slices.Clone(all)
	f(moved)
	var changes []edit.Change
	after := make([]edit.Range, len(ranges))
	by := 0
	for i, r := range ranges {
		if moved[i] != all[i] {
			changes = append(changes, edit.Change{From: r.From(), To: ends[i], Text: moved[i]})
		}
		grown := len(moved[i]) - len(all[i])
		after[i] = directed(edit.Range{Anchor: r.From() + by, Head: r.To() + by + grown}, r)
		by += grown
	}
	e.reorder(changes, edit.Select((v.sel.PrimaryIndex()+n)%len(ranges), after...), same)
}

func (e *Editor) reorder(changes []edit.Change, sel edit.Selection, same string) {
	if len(changes) == 0 {
		e.setSelection(e.view, sel)
		e.say("%s", same)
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
